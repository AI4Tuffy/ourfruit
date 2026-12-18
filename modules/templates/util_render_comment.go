// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package templates

import (
	"html/template"
	"path"
	"strings"

	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/modules/htmlutil"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/svg"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/gitdiff"
)

type ReviewPassage struct {
	Label   string
	Excerpt template.HTML
}

func (ut *RenderUtils) ReviewPassage(c *issues_model.Comment) ReviewPassage {
	passage := ReviewPassage{Label: path.Base(c.TreePath)}
	if c.TreePath == "paper.md" {
		passage.Label = ut.locale().TrString(util.Iif(c.Line < 0, "repo.paper.preview_base", "repo.paper.preview_proposed"))
	}
	if c.Patch == "" || c.Line == 0 {
		return passage
	}
	diff := gitdiff.CommentMustAsDiff(ut.ctx, c)
	if diff == nil {
		return passage
	}
	for _, section := range diff.Files[0].Sections {
		for _, line := range section.Lines {
			if line.IsDiffLineSection() || (int64(line.RightIdx) != c.Line && -int64(line.LeftIdx) != c.Line) {
				continue
			}
			text := strings.TrimPrefix(line.Content, line.GetLineTypeMarker())
			if line.IsTruncated {
				text += "…"
			}
			if c.TreePath == "paper.md" {
				passage.Excerpt = ut.FeedExcerptToHtml(text)
			}
			if passage.Excerpt == "" {
				passage.Excerpt = htmlutil.EscapeString(text)
			}
			return passage
		}
	}
	return passage
}

func timelineTitleChange(c *issues_model.Comment) (oldTitle, newTitle string, isToggle, isWip bool) {
	if c.Issue == nil || !c.Issue.IsPull {
		return c.OldTitle, c.NewTitle, false, false
	}
	oldTitle, wasWip := issues_model.CutWorkInProgressPrefix(c.OldTitle)
	newTitle, isWip = issues_model.CutWorkInProgressPrefix(c.NewTitle)
	oldTitle, newTitle = strings.TrimSpace(oldTitle), strings.TrimSpace(newTitle)
	return oldTitle, newTitle, wasWip != isWip && oldTitle == newTitle, isWip
}

func (ut *RenderUtils) RenderTimelineEventBadge(c *issues_model.Comment) template.HTML {
	if c.Type == issues_model.CommentTypeChangeTitle {
		_, _, isToggle, isWip := timelineTitleChange(c)
		if isToggle && !isWip {
			return svg.RenderHTML("octicon-eye")
		}
		return svg.RenderHTML("octicon-pencil")
	}
	setting.PanicInDevOrTesting("unimplemented comment type %v: %v", c.Type, c)
	return htmlutil.HTMLFormat("(CommentType:%v)", c.Type)
}

func (ut *RenderUtils) RenderTimelineEventComment(c *issues_model.Comment, createdStr template.HTML) template.HTML {
	if c.Type == issues_model.CommentTypeChangeTitle {
		locale := ut.locale()
		oldTitle, newTitle, isToggle, isWip := timelineTitleChange(c)
		if !isToggle {
			return locale.Tr("repo.issues.change_title_at", ut.RenderEmoji(oldTitle), ut.RenderEmoji(newTitle), createdStr)
		}
		trKey := util.Iif(isWip, "repo.pulls.marked_as_work_in_progress_at", "repo.pulls.marked_as_ready_for_review_at")
		return locale.Tr(trKey, createdStr)
	}
	setting.PanicInDevOrTesting("unimplemented comment type %v: %v", c.Type, c)
	return htmlutil.HTMLFormat("(Comment:%v,%v)", c.Type, c.Content)
}
