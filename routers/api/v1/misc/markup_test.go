// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package misc

import (
	go_context "context"
	"io"
	"net/http"
	"path"
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/services/contexttest"

	"github.com/stretchr/testify/assert"
)

const AppURL = "http://localhost:3000/"

func testRenderMarkup(t *testing.T, mode, filePath, text, expectedBody string, expectedCode int) {
	setting.AppURL = AppURL
	defer test.MockVariableValue(&markup.RenderBehaviorForTesting.DisableAdditionalAttributes, true)()
	context := path.Join("/user2/repo1/src/branch/main", path.Dir(filePath))
	options := api.MarkupOption{
		Mode:     mode,
		Text:     text,
		Context:  context,
		FilePath: filePath,
	}
	ctx, resp := contexttest.MockAPIContext(t, "POST /api/v1/markup")
	web.SetForm(ctx, &options)
	Markup(ctx)
	assert.Equal(t, expectedBody, resp.Body.String())
	assert.Equal(t, expectedCode, resp.Code)
	assert.Contains(t, resp.Header().Get("Content-Security-Policy"), "script-src * 'nonce-")
}

func testRenderMarkdown(t *testing.T, mode, text, responseBody string, responseCode int) {
	defer test.MockVariableValue(&markup.RenderBehaviorForTesting.DisableAdditionalAttributes, true)()
	setting.AppURL = AppURL
	context := "/user2/repo1/src/branch/main"
	options := api.MarkdownOption{
		Mode:    mode,
		Text:    text,
		Context: context,
	}
	ctx, resp := contexttest.MockAPIContext(t, "POST /api/v1/markdown")
	web.SetForm(ctx, &options)
	Markdown(ctx)
	assert.Equal(t, responseBody, resp.Body.String())
	assert.Equal(t, responseCode, resp.Code)
	assert.Contains(t, resp.Header().Get("Content-Security-Policy"), "script-src * 'nonce-")
}

func TestAPI_RenderGFM(t *testing.T) {
	markup.Init(&markup.RenderHelperFuncs{
		IsUsernameMentionable: func(ctx go_context.Context, username string) bool {
			return username == "r-lyeh"
		},
	})

	input := "[Link](test.md)\n![Image](image.png)"
	response := `<p><a href="http://localhost:3000/user2/repo1/src/branch/main/test.md" rel="nofollow">Link</a>
<a href="http://localhost:3000/user2/repo1/src/branch/main/image.png" target="_blank" rel="nofollow noopener"><img src="http://localhost:3000/user2/repo1/media/branch/main/image.png" alt="Image"/></a></p>
`
	testRenderMarkdown(t, "gfm", input, response, http.StatusOK)
	testRenderMarkup(t, "gfm", "", input, response, http.StatusOK)

	testRenderMarkup(t, "file", "path/new-file.md", input, `<p><a href="http://localhost:3000/user2/repo1/src/branch/main/path/test.md" rel="nofollow">Link</a>
<a href="http://localhost:3000/user2/repo1/src/branch/main/path/image.png" target="_blank" rel="nofollow noopener"><img src="http://localhost:3000/user2/repo1/media/branch/main/path/image.png" alt="Image"/></a></p>
`, http.StatusOK)

	testRenderMarkup(t, "file", "path/test.unknown", "## Test", "unable to find a render\n", http.StatusUnprocessableEntity)
	testRenderMarkup(t, "unknown", "", "## Test", "unsupported render mode: unknown\n", http.StatusUnprocessableEntity)
}

func TestAPI_RenderSimple(t *testing.T) {
	setting.AppURL = AppURL
	markup.RenderBehaviorForTesting.DisableAdditionalAttributes = true

	testCases := []struct {
		in, out string
		mode    string
	}{
		{in: "", out: ""},
		{in: "[[special-syntax]]", out: "<p>[[special-syntax]]</p>\n", mode: "markdown"},
		{in: "[[special|syntax]]", out: "<p>[[special|syntax]]</p>\n", mode: "markdown"},
		{in: "01234567890123456789", out: "<p>01234567890123456789</p>\n", mode: "gfm"}, // commit-like content should not crash the render
	}
	t.Run("markdown", func(t *testing.T) {
		for _, c := range testCases {
			options := api.MarkdownOption{Mode: c.mode, Text: c.in, Context: "/user2/repo1"}
			ctx, resp := contexttest.MockAPIContext(t, "POST /api/v1/markdown")
			web.SetForm(ctx, &options)
			Markdown(ctx)
			assert.Equal(t, c.out, resp.Body.String())
		}
	})
	t.Run("markdown-raw", func(t *testing.T) {
		for _, c := range testCases {
			ctx, resp := contexttest.MockAPIContext(t, "POST /api/v1/markdown")
			ctx.Req.Body = io.NopCloser(strings.NewReader(c.in))
			MarkdownRaw(ctx)
			assert.Equal(t, c.out, resp.Body.String())
		}
	})
}
