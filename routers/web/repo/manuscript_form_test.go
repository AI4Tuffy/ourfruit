// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"net/url"
	"strings"
	"testing"

	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/contexttest"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEditManuscriptBodyFormat(t *testing.T) {
	const source = "\n\\documentclass{article}\n\\begin{document}\n  Result.\n\\end{document}\n\n"
	const raw = "---\ntitle: Study\nkeywords: [test]\n---\n\nOld Markdown"
	ctx, _ := contexttest.MockContext(t, "POST /")
	ctx.Repo.Repository = &repo_model.Repository{ID: 1}
	ctx.Req.PostForm = url.Values{"paper_title": {"Study"}, "paper_body_format": {"latex"}}
	tex, err := submittedManuscript(ctx, raw, source)
	require.NoError(t, err)
	assert.Contains(t, tex, "keywords: [test]")
	assert.Contains(t, tex, "body_format: latex")
	prepareManuscriptForm(ctx, tex)
	assert.Equal(t, paper.Metadata{Title: "Study", Keywords: []string{"test"}, BodyFormat: "latex"}, ctx.Data["ManuscriptFields"])
	assert.Equal(t, source, ctx.Data["FileContent"])
	repeated, err := submittedManuscript(ctx, tex, source)
	require.NoError(t, err)
	assert.Equal(t, tex, repeated)

	ctx.Req.PostForm.Set("paper_body_eol", "crlf")
	assert.Equal(t, "a\r\nb", manuscriptFormBody(ctx.Req.PostForm, "a\nb"))
	ctx.Req.PostForm.Set("paper_body_eol", "lf")
	assert.Equal(t, "a\nb", manuscriptFormBody(ctx.Req.PostForm, "a\r\nb"))
	ctx.Req.PostForm.Del("paper_body_format")
	ctx.Req.PostForm.Set("paper_title", "Updated")
	edited, err := submittedManuscript(ctx, tex, strings.ReplaceAll(source, "\n", "\r\n"))
	require.NoError(t, err)
	meta, body, err := paper.SplitManuscriptForEdit(edited)
	require.NoError(t, err)
	assert.Equal(t, paper.Metadata{Title: "Updated", Keywords: []string{"test"}, BodyFormat: "latex"}, meta)
	assert.Equal(t, source, body)

	ctx.Req.PostForm.Set("paper_body_format", "markdown")
	md, err := submittedManuscript(ctx, edited, "\n# Results\n")
	require.NoError(t, err)
	assert.NotContains(t, md, "body_format:")
	prepareManuscriptForm(ctx, md)
	assert.Equal(t, "\n# Results\n", ctx.Data["FileContent"])
	ctx.Req.PostForm.Set("paper_body_format", "unknown")
	_, err = submittedManuscript(ctx, edited, source)
	require.ErrorIs(t, err, util.ErrInvalidArgument)
}
