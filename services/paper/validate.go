// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
)

const (
	ManuscriptCheckContext = "paper/manuscript"
	ManuscriptCheckPassed  = "Manuscript preview passed"
)

type ValidationSeverity string

const (
	ValidationSeverityError   ValidationSeverity = "error"
	ValidationSeverityWarning ValidationSeverity = "warning"
)

type ValidationIssue struct {
	Reference, DuplicateOf int                `json:"-"`
	Code                   string             `json:"code"`
	Severity               ValidationSeverity `json:"severity"`
	Message                string             `json:"message"`
	Target                 string             `json:"target,omitempty"`
}

type ValidationResult struct {
	EvidenceLevel int               `json:"evidence_level"`
	Valid         bool              `json:"valid"`
	Issues        []ValidationIssue `json:"issues"`
	Metadata      Metadata          `json:"metadata"`
	Body          []byte            `json:"-"`
	TooLarge      bool              `json:"too_large"`
	Missing       bool              `json:"missing"`
}

func ValidateManuscript(ctx context.Context, gitRepo *git.Repository, commit *git.Commit, maxBytes int64) (*ValidationResult, error) {
	res := &ValidationResult{Issues: []ValidationIssue{}}
	entry, err := ManuscriptEntry(ctx, gitRepo, commit)
	if errors.Is(err, util.ErrNotExist) {
		res.Missing = true
		res.Issues = append(res.Issues, ValidationIssue{
			Code:     "manuscript_missing",
			Severity: ValidationSeverityError,
			Message:  "Missing manuscript file " + ManuscriptPath,
			Target:   ManuscriptPath,
		})
		return res, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ValidateManuscript: %w", err)
	}

	blob := entry.Blob(gitRepo)
	if maxBytes > 0 && blob.Size(ctx) >= maxBytes {
		res.TooLarge = true
		res.Issues = append(res.Issues, ValidationIssue{
			Code:     "manuscript_too_large",
			Severity: ValidationSeverityError,
			Message:  fmt.Sprintf("Manuscript file %s exceeds the preview size limit", ManuscriptPath),
			Target:   ManuscriptPath,
		})
		return res, nil
	}

	raw, err := blob.GetBlobBytes(ctx, maxBytes)
	if err != nil {
		return nil, fmt.Errorf("ValidateManuscript: %w", err)
	}

	meta, body, err := manuscriptFiles(ctx, gitRepo, commit, raw, maxBytes)
	res.Metadata = meta
	if err != nil {
		res.Body = raw
		if meta.MultiFile {
			res.Issues = append(res.Issues, ValidationIssue{Code: "invalid_files", Severity: ValidationSeverityError, Message: "Check paper.yaml and references.yaml / 请检查论文信息和参考文献文件", Target: "paper.yaml"})
		} else if startsWithYAMLFrontmatter(raw) {
			res.Issues = append(res.Issues, ValidationIssue{
				Code:     "invalid_frontmatter",
				Severity: ValidationSeverityError,
				Message:  "Invalid YAML frontmatter in " + ManuscriptPath,
				Target:   ManuscriptPath,
			})
		} else {
			res.Issues = append(res.Issues, ValidationIssue{
				Code:     "missing_frontmatter",
				Severity: ValidationSeverityWarning,
				Message:  "Manuscript is missing YAML frontmatter metadata",
				Target:   ManuscriptPath,
			})
		}
	} else {
		res.Body = body
		if number, first := duplicateReference(res.Metadata.References); first != 0 {
			res.Issues = append(res.Issues, ValidationIssue{
				Code: "duplicate_reference", Severity: ValidationSeverityError,
				Reference: number, DuplicateOf: first,
				Message: fmt.Sprintf("Reference %d duplicates reference %d.", number, first),
			})
		}
		if strings.TrimSpace(res.Metadata.Title) == "" {
			res.Issues = append(res.Issues, ValidationIssue{
				Code:     "missing_title",
				Severity: ValidationSeverityWarning,
				Message:  "Frontmatter metadata is missing a title",
				Target:   "title",
			})
		}
		if !meta.MultiFile && strings.TrimSpace(strings.Join(res.Metadata.Authors, "")) == "" {
			res.Issues = append(res.Issues, ValidationIssue{Code: "missing_authors", Severity: ValidationSeverityWarning, Message: "Frontmatter metadata is missing authors", Target: "authors"})
		}
		if strings.TrimSpace(res.Metadata.Abstract) == "" {
			res.Issues = append(res.Issues, ValidationIssue{Code: "missing_abstract", Severity: ValidationSeverityWarning, Message: "Frontmatter metadata is missing an abstract", Target: "abstract"})
		}
	}

	var imageTargets, linkTargets []string
	seenImages := make(map[string]struct{})
	seenLinks := make(map[string]struct{})
	addImage := func(dest string) {
		if _, ok := seenImages[dest]; !ok {
			seenImages[dest] = struct{}{}
			imageTargets = append(imageTargets, dest)
		}
	}
	addLink := func(dest string) {
		if _, ok := seenLinks[dest]; !ok {
			seenLinks[dest] = struct{}{}
			linkTargets = append(linkTargets, dest)
		}
	}

	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	source := res.Body
	if res.Metadata.BodyFormat == BodyFormatLaTeX {
		source = []byte(res.Metadata.ReadingMarkdown(string(source)))
	}
	doc := md.Parser().Parse(text.NewReader(source))
	if err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Image:
			addImage(string(node.Destination))
		case *ast.Link:
			addLink(string(node.Destination))
		case *ast.HTMLBlock:
			var buf bytes.Buffer
			for i := 0; i < node.Lines().Len(); i++ {
				seg := node.Lines().At(i)
				buf.Write(seg.Value(source))
			}
			collectHTMLImageSrcs(buf.String(), addImage)
		case *ast.RawHTML:
			var buf bytes.Buffer
			for i := 0; i < node.Segments.Len(); i++ {
				seg := node.Segments.At(i)
				buf.Write(seg.Value(source))
			}
			collectHTMLImageSrcs(buf.String(), addImage)
		}
		return ast.WalkContinue, nil
	}); err != nil {
		return nil, fmt.Errorf("ValidateManuscript: %w", err)
	}

	for _, rawDest := range imageTargets {
		cleaned, isLocal := resolveLocalAssetPath(rawDest)
		if !isLocal {
			continue
		}
		exists, err := treeEntryExists(ctx, gitRepo, commit, cleaned, true)
		if err != nil {
			return nil, fmt.Errorf("ValidateManuscript: %w", err)
		}
		if !exists {
			res.Issues = append(res.Issues, ValidationIssue{
				Code:     "missing_image",
				Severity: ValidationSeverityError,
				Message:  "Referenced image does not exist in commit: " + rawDest,
				Target:   rawDest,
			})
		}
	}

	for _, rawDest := range linkTargets {
		cleaned, isLocal := resolveLocalAssetPath(rawDest)
		if !isLocal {
			continue
		}
		if strings.HasPrefix(cleaned, MaterialsDir+"/") || cleaned == MaterialsDir {
			exists, err := treeEntryExists(ctx, gitRepo, commit, cleaned, false)
			if err != nil {
				return nil, fmt.Errorf("ValidateManuscript: %w", err)
			}
			if !exists {
				res.Issues = append(res.Issues, ValidationIssue{
					Code:     "missing_material",
					Severity: ValidationSeverityError,
					Message:  "Referenced material does not exist in commit: " + rawDest,
					Target:   rawDest,
				})
			}
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(rawDest), "./") || path.Ext(cleaned) != "" {
			exists, err := treeEntryExists(ctx, gitRepo, commit, cleaned, false)
			if err != nil {
				return nil, fmt.Errorf("ValidateManuscript: %w", err)
			}
			if !exists {
				res.Issues = append(res.Issues, ValidationIssue{
					Code:     "missing_link",
					Severity: ValidationSeverityWarning,
					Message:  "Referenced local file does not exist in commit: " + rawDest,
					Target:   rawDest,
				})
			}
		}
	}

	res.Valid = !slices.ContainsFunc(res.Issues, func(issue ValidationIssue) bool {
		return issue.Severity == ValidationSeverityError
	})
	if len(res.Issues) == 0 && len(bytes.TrimSpace(res.Body)) > 0 {
		res.EvidenceLevel = 1
		files, err := Materials(ctx, gitRepo, commit)
		if err != nil {
			return nil, fmt.Errorf("ValidateManuscript: %w", err)
		}
		if len(files) > 0 {
			res.EvidenceLevel = 2
		}
	}
	return res, nil
}

func startsWithYAMLFrontmatter(raw []byte) bool {
	line, _, _ := bytes.Cut(raw, []byte{'\n'})
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(line), "\ufeff"))
	return len(trimmed) >= 3 && strings.Trim(trimmed, "-") == ""
}

func collectHTMLImageSrcs(src string, addImage func(string)) {
	z := html.NewTokenizer(strings.NewReader(src))
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			tagName, hasAttr := z.TagName()
			if !strings.EqualFold(string(tagName), "img") {
				continue
			}
			for hasAttr {
				key, val, more := z.TagAttr()
				hasAttr = more
				if strings.EqualFold(string(key), "src") {
					addImage(string(val))
				}
			}
		}
	}
}

func resolveLocalAssetPath(rawDest string) (string, bool) {
	trimmed := strings.TrimSpace(rawDest)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", false
	}
	if u, err := url.Parse(trimmed); err == nil {
		if u.Scheme != "" || u.Host != "" {
			return "", false
		}
		trimmed = u.Path
	} else {
		if before, _, ok := strings.Cut(trimmed, "#"); ok {
			trimmed = before
		}
		if before, _, ok := strings.Cut(trimmed, "?"); ok {
			trimmed = before
		}
	}
	cleaned := path.Clean(strings.TrimPrefix(trimmed, "./"))
	if cleaned == "" || cleaned == "." {
		return "", false
	}
	return cleaned, true
}

func treeEntryExists(ctx context.Context, gitRepo *git.Repository, commit *git.Commit, target string, fileOnly bool) (bool, error) {
	if strings.Contains(target, "\\") || !fs.ValidPath(target) {
		return false, nil
	}
	entry, err := commit.GetTreeEntryByPath(ctx, gitRepo, target)
	if errors.Is(err, util.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if fileOnly {
		return entry.IsRegular() || entry.IsExecutable(), nil
	}
	return true, nil
}
