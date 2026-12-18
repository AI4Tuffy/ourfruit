// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/citation"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

type Citation struct {
	FileName string `json:"file_name"`
	APA      string `json:"apa"`
	BibTeX   string `json:"bibtex"`
}

// ResolveCitation loads CITATION.cff/CITATION.bib from the commit or synthesizes citations from paper.md metadata.
func ResolveCitation(ctx context.Context, gitRepo *git.Repository, repo *repo_model.Repository, commit *git.Commit, version, pageURL string) (*Citation, error) {
	if commit == nil || gitRepo == nil {
		return nil, util.ErrNotExist
	}

	allEntries, err := commit.Tree().ListEntries(ctx, gitRepo)
	if err != nil {
		return nil, fmt.Errorf("ResolveCitation: %w", err)
	}
	isBlobSupported := func(entry *git.TreeEntry) bool {
		return entry.IsRegular() || entry.IsExecutable() || entry.IsLink()
	}
	const nameCff = "CITATION.cff"
	const nameBib = "CITATION.bib"
	for _, name := range []string{nameCff, nameBib} {
		idx := slices.IndexFunc(allEntries, func(entry *git.TreeEntry) bool {
			return isBlobSupported(entry) && util.AsciiEqualFold(entry.Name(), name)
		})
		if idx == -1 {
			continue
		}
		entry := allEntries[idx]
		if entry.IsLink() {
			res, err := git.EntryFollowLinks(ctx, gitRepo, commit, entry.Name(), entry)
			if err != nil || !isBlobSupported(res.TargetEntry) {
				continue
			}
			entry = res.TargetEntry
		}
		content, err := entry.Blob(gitRepo).GetBlobContent(ctx, citation.MaxContentSize+1)
		if err != nil {
			continue
		}
		apa, bibtex := "", content
		if name == nameCff {
			apa, bibtex = citation.FormatCFF(content)
		}
		if citation.IsLikelyBibTeX(bibtex) {
			return &Citation{
				FileName: allEntries[idx].Name(),
				APA:      apa,
				BibTeX:   bibtex,
			}, nil
		}
	}

	maxSize := setting.UI.MaxDisplayFileSize
	if maxSize <= 0 {
		maxSize = 5 * 1024 * 1024
	}
	m, err := ReadManuscript(ctx, gitRepo, commit, maxSize)
	if errors.Is(err, util.ErrNotExist) {
		return nil, util.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("ResolveCitation: %w", err)
	}

	if m.Metadata.MultiFile && repo != nil {
		var revisionID int64
		if version != "" {
			rev, err := paper_model.GetPaperRevisionByCommit(ctx, repo.ID, commit.ID.String())
			if err != nil && !errors.Is(err, util.ErrNotExist) {
				return nil, err
			}
			if rev != nil {
				revisionID = rev.ID
			}
		}
		if err := m.Metadata.LoadByline(ctx, repo.ID, revisionID); err != nil {
			return nil, err
		}
	}
	title := strings.TrimSpace(m.Metadata.Title)
	if title == "" && repo != nil {
		title = repo.Name
	}
	if title == "" {
		title = "Untitled paper"
	}

	authors := make([]string, 0, len(m.Metadata.Authors))
	for _, a := range m.Metadata.Authors {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			authors = append(authors, trimmed)
		}
	}

	year := commit.Author.When.UTC().Format("2006")
	keyBase := "paper"
	if repo != nil && repo.Name != "" {
		keyBase = sanitizeBibKey(repo.Name)
	}
	if len(authors) > 0 {
		keyBase = sanitizeBibKey(authors[0]) + year
	} else {
		keyBase += year
	}

	authorAPA := "Unknown author"
	if len(authors) > 0 {
		authorAPA = strings.Join(authors, ", ")
	}
	apa := fmt.Sprintf("%s (%s). %s.", authorAPA, year, title)
	if version != "" {
		apa += " [" + version + "]."
	}
	if pageURL != "" {
		apa += " " + pageURL
	}

	var bib strings.Builder
	fmt.Fprintf(&bib, "@misc{%s,\n", keyBase)
	fmt.Fprintf(&bib, "  title = {%s},\n", escapeBibValue(title))
	if len(authors) > 0 {
		escapedAuthors := make([]string, len(authors))
		for i, a := range authors {
			escapedAuthors[i] = escapeBibValue(a)
		}
		fmt.Fprintf(&bib, "  author = {%s},\n", strings.Join(escapedAuthors, " and "))
	}
	fmt.Fprintf(&bib, "  year = {%s}", year)
	if version != "" {
		fmt.Fprintf(&bib, ",\n  version = {%s}", escapeBibValue(version))
	}
	if pageURL != "" {
		fmt.Fprintf(&bib, ",\n  url = {%s}", escapeBibValue(pageURL))
	}
	bib.WriteString("\n}")

	return &Citation{
		FileName: ManuscriptPath,
		APA:      apa,
		BibTeX:   bib.String(),
	}, nil
}

func sanitizeBibKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else if unicode.IsSpace(r) || r == '-' || r == '_' {
			if b.Len() > 0 {
				break
			}
		}
	}
	if b.Len() == 0 {
		return "paper"
	}
	return b.String()
}

func escapeBibValue(s string) string {
	return strings.TrimSpace(strings.NewReplacer(
		"\r\n", " ", "\n", " ", "\r", " ",
		`\`, `\textbackslash{}`, "{", `\{`, "}", `\}`,
		"&", `\&`, "%", `\%`, "#", `\#`, "_", `\_`, "$", `\$`,
		"^", `\textasciicircum{}`, "~", `\textasciitilde{}`,
	).Replace(s))
}
