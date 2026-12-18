// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/markup/latex"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/services/contexttest"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreatePaperFormKeepsBody(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx, resp := contexttest.MockContext(t, "POST /repo/create")
	contexttest.LoadUser(t, ctx, 2)
	const body = "\n\\section{Results}\r\n\r\n$42$\n"
	ctx.Req.PostForm = url.Values{
		"uid": {"2"}, "repo_name": {"study"}, "paper_fields": {"1"},
		"paper_title": {"A study"}, "paper_body": {body}, "paper_body_format": {"latex"},
		"cite": {"bad"}, "cite_relation": {"cites"}, "cite_version": {""},
	}
	ctx.Req.Form = ctx.Req.PostForm
	ctx.Req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	web.Bind[*forms.CreateRepoForm]()(resp, ctx.Req)
	CreatePost(ctx)
	require.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, 3, ctx.Data["PaperCreateStep"])
	assert.Equal(t, body, ctx.Data["paper_body"])
	meta, ok := ctx.Data["ManuscriptFields"].(paper.Metadata)
	require.True(t, ok)
	assert.Equal(t, paper.BodyFormatLaTeX, meta.BodyFormat)
}

func TestPreviewLaTeXSizeLimit(t *testing.T) {
	ctx, resp := contexttest.MockContext(t, "POST /repo/create/latex-preview")
	ctx.Req.PostForm = url.Values{"paper_body": {strings.Repeat("a", latex.MaxSourceSize+1)}}
	PreviewLaTeX(ctx)
	assert.Equal(t, http.StatusRequestEntityTooLarge, resp.Code)
}

func TestCreatePaperPreview(t *testing.T) {
	const endpoint = "POST /repo/create/preview"
	ctx, resp := contexttest.MockContext(t, endpoint)
	ctx.Doer = &user_model.User{Name: "creator", FullName: "Ana"}
	ctx.Req.PostForm = url.Values{
		"paper_title": {" Results "}, "paper_authors": {"Ana\r\nBo"}, "paper_abstract": {"Summary"},
		"paper_body": {"**Study**\n\n![Chart](https://example.org/a)\n\n<video src=\"https://example.org/a\"></video><script>bad()</script>"},
		"cite":       {"https://doi.org/10.1000/example"}, "cite_relation": {"cites"}, "cite_version": {""},
	}
	CreatePaperPreview(ctx)
	require.Equal(t, http.StatusOK, resp.Code)
	assert.Equal(t, paper.Metadata{
		Title: "Results", Authors: []string{"Ana"}, Abstract: "Summary",
		References: []paper.Reference{{DOI: "10.1000/example"}},
	}, ctx.Data["PaperMeta"])
	assert.Equal(t, []*paper.ReadingReference{{Position: 1, DOI: "10.1000/example"}}, ctx.Data["References"])
	body, ok := ctx.Data["PaperBody"].(template.HTML)
	require.True(t, ok)
	assert.Contains(t, body, "<strong>Study</strong>")
	assert.Contains(t, body, "Chart")
	assert.NotContains(t, body, "<img")
	assert.NotContains(t, body, "<video")
	assert.NotContains(t, body, "<script")

	defer test.MockVariableValue(&setting.UI.MaxDisplayFileSize, 64)()
	for _, tc := range []struct {
		form    url.Values
		step    int
		message string
	}{
		{url.Values{"paper_title": {" "}}, 1, "repo.paper.invalid_title"},
		{url.Values{"paper_title": {"Study"}, "paper_body_format": {"other"}}, 2, "repo.paper.invalid_body_format"},
		{url.Values{"paper_title": {"Study"}, "paper_body": {strings.Repeat("x", 60)}}, 2, "repo.editor.cannot_edit_too_large_file"},
		{url.Values{"paper_title": {"Study"}, "cite": {"bad"}}, 3, "repo.paper.invalid_references"},
		{url.Values{"paper_title": {"Study"}, "cite": {"bad"}, "cite_version": {""}, "cite_relation": {"cites"}}, 3, "repo.paper.invalid_reference:1"},
	} {
		ctx, resp := contexttest.MockContext(t, endpoint)
		ctx.Doer = &user_model.User{Name: "creator", FullName: "Ana"}
		ctx.Req.PostForm = tc.form
		CreatePaperPreview(ctx)
		require.Equal(t, http.StatusBadRequest, resp.Code)
		var result struct {
			Step         int    `json:"step"`
			ErrorMessage string `json:"errorMessage"`
		}
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &result))
		assert.Equal(t, tc.step, result.Step)
		assert.Equal(t, tc.message, result.ErrorMessage)
	}
}
