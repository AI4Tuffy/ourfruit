// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package templates

import (
	"html/template"
	"testing"

	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/modules/reqctx"
	"github.com/AI4Tuffy/ourfruit/modules/translation"

	"github.com/stretchr/testify/assert"
)

func TestReviewPassage(t *testing.T) {
	ut := newTestRenderUtils(t)
	comment := &issues_model.Comment{
		TreePath: "paper.md",
		Line:     -2,
		Patch:    "diff --git a/paper.md b/paper.md\n--- a/paper.md\n+++ b/paper.md\n@@ -1,2 +1,2 @@\n Context\n-Previous count\n+**Updated** count\n",
	}
	passage := ut.ReviewPassage(comment)
	assert.Equal(t, "repo.paper.preview_base", passage.Label)
	assert.Equal(t, "<p dir=\"auto\">Previous count</p>\n", string(passage.Excerpt))

	comment.Line = 2
	comment.Invalidated = true
	passage = ut.ReviewPassage(comment)
	assert.Equal(t, "repo.paper.preview_proposed", passage.Label)
	assert.Equal(t, "<p dir=\"auto\"><strong>Updated</strong> count</p>\n", string(passage.Excerpt))

	comment.TreePath = "materials/data/counts.csv"
	comment.Patch = "diff --git a/counts.csv b/counts.csv\n--- a/counts.csv\n+++ b/counts.csv\n@@ -1 +1,2 @@\n Metric\n+<strong>literal</strong>\n"
	passage = ut.ReviewPassage(comment)
	assert.Equal(t, "counts.csv", passage.Label)
	assert.Equal(t, "&lt;strong&gt;literal&lt;/strong&gt;", string(passage.Excerpt))
}

func TestRenderTimelineEventComment(t *testing.T) {
	ctx := reqctx.NewRequestContextForTest(t)
	ctx.SetContextValue(translation.ContextKey, &translation.MockLocale{})
	ut := &RenderUtils{ctx: ctx}
	var createdStr template.HTML = "(created-at)"

	c := &issues_model.Comment{Issue: &issues_model.Issue{IsPull: true}, Type: issues_model.CommentTypeChangeTitle, OldTitle: "WIP: title", NewTitle: "title"}
	assert.Equal(t, "repo.pulls.marked_as_ready_for_review_at:(created-at)", string(ut.RenderTimelineEventComment(c, createdStr)))

	c.OldTitle, c.NewTitle = "title", "WIP: title"
	assert.Equal(t, "repo.pulls.marked_as_work_in_progress_at:(created-at)", string(ut.RenderTimelineEventComment(c, createdStr)))

	c.OldTitle, c.NewTitle = "WIP: title", "WIP: new title"
	assert.Equal(t, "repo.issues.change_title_at:title,new title,(created-at)", string(ut.RenderTimelineEventComment(c, createdStr)))

	c.Issue.IsPull = false
	c.OldTitle = "title"
	assert.Equal(t, "repo.issues.change_title_at:title,WIP: new title,(created-at)", string(ut.RenderTimelineEventComment(c, createdStr)))
}
