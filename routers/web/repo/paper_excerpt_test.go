// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"strings"
	"testing"

	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/services/contexttest"
	"github.com/AI4Tuffy/ourfruit/services/gitdiff"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaperExcerpt(t *testing.T) {
	ctx, _ := contexttest.MockContext(t, "/")
	raw := strings.Join([]string{
		"---", "title: Study", "authors: [Alice, Bob]", "abstract: '<script>unsafe</script>'", "---",
		"", "## **阅读**结果", "", "| 组别 | 完成 |", "| --- | --- |", "| 连续 | 16 |", "| 分段 | 18 |",
		"", "完成率相差 **10** 个百分点。", "", "~~~", "# literal", "~~~", "", "![图](figure.png)",
	}, "\r\n")
	e := newPaperExcerpt(ctx, raw, "paper.md", "abc123")
	assert.Equal(t, ctx.Locale.TrString("repo.paper.manuscript_details"), e.heading(3))
	assert.Empty(t, e.heading(6))
	assert.Equal(t, "阅读结果", e.heading(12))
	assert.Equal(t, "阅读结果", e.heading(20))
	render := func(first, last int) string {
		out, err := e.render(first, last)
		require.NoError(t, err)
		return string(out)
	}
	meta := render(3, 4)
	assert.Contains(t, meta, "Alice · Bob")
	assert.Contains(t, meta, "&lt;script&gt;")
	assert.NotContains(t, meta, "Study")
	assert.Contains(t, render(7, 7), "<h2")
	assert.Contains(t, render(9, 9), "<table")
	row := render(12, 12)
	assert.Contains(t, row, "<table")
	assert.Contains(t, row, "组别")
	assert.Contains(t, row, "分段")
	assert.NotContains(t, row, "连续")
	assert.Contains(t, render(14, 14), "<strong>10</strong>")
	assert.Contains(t, render(17, 17), "<code")
	assert.Contains(t, render(20, 20), "/commit/abc123/figure.png")
	assert.Empty(t, render(13, 13))

	e = newPaperExcerpt(ctx, "## Method\n\nSee [details](javascript:alert(1))", "paper.md", "")
	assert.Equal(t, "Method", e.heading(3))
	assert.NotContains(t, render(3, 3), "javascript:")
}

func TestPaperChanges(t *testing.T) {
	ctx, _ := contexttest.MockContext(t, "/")
	section := &gitdiff.DiffLine{Type: gitdiff.DiffLineSection, SectionInfo: &gitdiff.DiffLineSectionInfo{RightIdx: 4, RightHunkSize: 2}}
	gitdiff.FillHiddenCommentIDsForDiffLine(section, map[int64][]*issues_model.Comment{
		2: {{ID: 22}},
		1: {{ID: 11}},
	})
	parts := groupPaperChanges(&gitdiff.DiffFile{Sections: []*gitdiff.DiffSection{{Lines: []*gitdiff.DiffLine{
		section,
		{Type: gitdiff.DiffLinePlain, RightIdx: 4, Comments: issues_model.CommentList{{ID: 44}}},
		{Type: gitdiff.DiffLineDel, LeftIdx: 5},
		{Type: gitdiff.DiffLineAdd, RightIdx: 5},
	}}}})
	require.Len(t, parts, 4)
	assert.Equal(t, 1, parts.Count())
	assert.Equal(t, int64(11), parts[0].After[0].Comments[0].ID)
	assert.Equal(t, int64(22), parts[1].After[0].Comments[0].ID)
	source := "## 结果\n最初观察\n\n第二次观察\n完成了 "
	before := newPaperExcerpt(ctx, source+"16 次。", "paper.md", "")
	after := newPaperExcerpt(ctx, source+"18 次。&lt;script&gt;", "paper.md", "")
	require.NoError(t, renderPaperChanges(parts, before, after))
	assert.Contains(t, string(parts[1].Revised), "最初观察")
	assert.Equal(t, "结果", parts[3].Heading)
	assert.Contains(t, string(parts[3].Revised), "<mark>")
	assert.Contains(t, string(parts[3].Revised), "&lt;script&gt;")
	assert.NotContains(t, string(parts[3].Revised), "<script>")
}
