// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"html"
	"html/template"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/htmlutil"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/gitdiff"

	"github.com/sergi/go-diff/diffmatchpatch"
)

type paperChange struct {
	Section           *gitdiff.DiffSection
	Heading           string
	Before, After     []*gitdiff.DiffLine
	Original, Revised template.HTML
	Context           bool
}

type paperChanges []*paperChange

func (changes paperChanges) Count() int {
	n := 0
	for _, change := range changes {
		if !change.Context {
			n++
		}
	}
	return n
}

func groupPaperChanges(file *gitdiff.DiffFile) paperChanges {
	var changes paperChanges
	for _, section := range file.Sections {
		var current *paperChange
		for _, line := range section.Lines {
			if !line.IsDiffLineAdd() && !line.IsDiffLineDel() {
				current = nil
				if line.IsDiffLineSection() && line.SectionInfo != nil {
					for _, commented := range line.SectionInfo.CommentedLines {
						changes = append(changes, &paperChange{Section: section, After: []*gitdiff.DiffLine{commented}, Context: true})
					}
				} else if len(line.Comments) > 0 {
					changes = append(changes, &paperChange{Section: section, After: []*gitdiff.DiffLine{line}, Context: true})
				}
				continue
			}
			if current == nil {
				current = &paperChange{Section: section}
				changes = append(changes, current)
			}
			if line.IsDiffLineDel() {
				current.Before = append(current.Before, line)
			} else {
				current.After = append(current.After, line)
			}
		}
	}
	return changes
}

func readPaperExcerpt(ctx *context.Context, blob *git.Blob, path, sha string) (*paperExcerpt, error) {
	raw, err := blob.GetBlobContent(ctx, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return nil, err
	}
	return newPaperExcerpt(ctx, raw, path, sha), nil
}

func preparePaperChanges(ctx *context.Context, diff *gitdiff.Diff, beforeID, afterID string) error {
	changes := make(map[string]paperChanges)
	for _, file := range diff.Files {
		if file.IsIncomplete || file.IsBin || file.IsSubmodule {
			continue
		}
		parts := groupPaperChanges(file)
		if strings.HasSuffix(file.GetDiffFileName(), ".md") && len(parts) != 0 {
			var before, after *paperExcerpt
			var err error
			if file.LeftBlob != nil && file.LeftBlobSize < setting.UI.MaxDisplayFileSize {
				before, err = readPaperExcerpt(ctx, file.LeftBlob, file.OldName, beforeID)
				if err != nil {
					return err
				}
			}
			if file.RightBlob != nil && file.RightBlobSize < setting.UI.MaxDisplayFileSize {
				after, err = readPaperExcerpt(ctx, file.RightBlob, file.Name, afterID)
				if err != nil {
					return err
				}
			}
			if err := renderPaperChanges(parts, before, after); err != nil {
				return err
			}
		}
		changes[file.Name] = parts
	}
	ctx.Data["PaperChanges"] = changes
	return nil
}

func renderPaperChanges(parts []*paperChange, before, after *paperExcerpt) error {
	for _, part := range parts {
		var err error
		if lines := part.Before; len(lines) > 0 && before != nil {
			first := lines[0].LeftIdx
			part.Heading = before.heading(first)
			part.Original, err = before.render(first, lines[len(lines)-1].LeftIdx)
			if err != nil {
				return err
			}
		}
		if lines := part.After; len(lines) > 0 && after != nil {
			first := lines[0].RightIdx
			if heading := after.heading(first); heading != "" {
				part.Heading = heading
			}
			part.Revised, err = after.render(first, lines[len(lines)-1].RightIdx)
			if err != nil {
				return err
			}
		}
		part.highlightWords()
	}
	return nil
}

func plainParagraph(content template.HTML) string {
	s := strings.TrimSpace(string(content))
	s = strings.Replace(s, "<p dir=\"auto\">", "<p>", 1)
	if !strings.HasPrefix(s, "<p>") || !strings.HasSuffix(s, "</p>") {
		return ""
	}
	s = s[len("<p>") : len(s)-len("</p>")]
	if strings.Contains(s, "<") {
		return ""
	}
	return html.UnescapeString(s)
}

// Only diff plain paragraphs. Formatted passages keep the renderer's intact HTML.
func (part *paperChange) highlightWords() {
	oldText, newText := plainParagraph(part.Original), plainParagraph(part.Revised)
	if oldText == "" || newText == "" || len(oldText)+len(newText) > 8*1024 {
		return
	}
	dmp := diffmatchpatch.New()
	dmp.DiffTimeout = 10 * time.Millisecond
	edits := dmp.DiffCleanupSemantic(dmp.DiffMain(oldText, newText, false))
	if len(edits) == 2 && edits[0].Type == diffmatchpatch.DiffDelete && edits[1].Type == diffmatchpatch.DiffInsert {
		return
	}
	var left, right htmlutil.HTMLBuilder
	for _, edit := range edits {
		switch edit.Type {
		case diffmatchpatch.DiffEqual:
			left.WriteString(edit.Text)
			right.WriteString(edit.Text)
		case diffmatchpatch.DiffDelete:
			left.WriteFormatf("<mark>%s</mark>", edit.Text)
		case diffmatchpatch.DiffInsert:
			right.WriteFormatf("<mark>%s</mark>", edit.Text)
		}
	}
	part.Original = htmlutil.HTMLFormat("<p dir=\"auto\">%s</p>", left.HTMLString())
	part.Revised = htmlutil.HTMLFormat("<p dir=\"auto\">%s</p>", right.HTMLString())
}
