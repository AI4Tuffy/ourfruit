// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"html/template"
	"net/http"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/latex"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

func CreatePaperPreview(ctx *context.Context) {
	body := ctx.Req.PostFormValue("paper_body")
	body = manuscriptFormBody(ctx.Req.PostForm, body)
	meta, step, err := createManuscriptForm(ctx, body)
	if err != nil {
		if msg, code := util.ErrorUnwrapForUser(err, ctx.Locale); code != 0 {
			ctx.JSON(code, map[string]any{"errorMessage": msg, "renderFormat": "text", "step": step})
		} else {
			ctx.JSONErrorAuto(err)
		}
		return
	}
	refs, err := paper.ReadingReferences(ctx, ctx.Doer, 0, nil, meta.References)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	rendered, err := renderInitialBody(ctx, meta, body, refs)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	renderManuscriptPreview(ctx, refs, meta, rendered)
}

func PreviewLaTeX(ctx *context.Context) {
	source := ctx.Req.PostFormValue("paper_body")
	if int64(len(source)) >= setting.UI.MaxDisplayFileSize || len(source) > latex.MaxSourceSize {
		ctx.JSON(http.StatusRequestEntityTooLarge, map[string]string{"errorMessage": ctx.Locale.TrString("repo.editor.cannot_edit_too_large_file")})
		return
	}
	meta := paper.Metadata{BodyFormat: paper.BodyFormatLaTeX}
	var refs []*paper.ReadingReference
	for _, key := range ctx.Req.PostForm["cite_key"] {
		refs = append(refs, &paper.ReadingReference{CiteKey: key})
	}
	rendered, err := renderInitialBody(ctx, meta, source, refs)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.Data["PaperBody"] = rendered
	ctx.HTML(http.StatusOK, "paper/shared/preview_body")
}

func renderInitialBody(ctx *context.Context, meta paper.Metadata, body string, refs []*paper.ReadingReference) (template.HTML, error) {
	rctx := markup.NewRenderContext(ctx).WithEnableHeadingIDGeneration(true).WithRelativePath(paper.ManuscriptPath)
	rendered, err := paper.RenderBody(rctx, meta, body, refs)
	if err != nil {
		return "", err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(rendered)))
	if err != nil {
		return "", err
	}
	// Pasted content must not contact media hosts during preview.
	doc.Find("video, audio, source, iframe, embed, object").Remove()
	doc.Find("img").Each(func(_ int, img *goquery.Selection) {
		img.ReplaceWithNodes(&html.Node{Type: html.TextNode, Data: img.AttrOr("alt", "")})
	})
	content, err := doc.Find("body").Html()
	return template.HTML(content), err
}

func previewManuscript(ctx *context.Context, content string) {
	meta, body, err := paper.SplitManuscriptForEdit(content)
	if err != nil {
		ctx.JSONError(ctx.Tr("repo.paper.invalid_details"))
		return
	}
	refs, err := paper.ReadingReferences(ctx, ctx.Doer, ctx.Repo.Repository.ID, nil, meta.References)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	rendered, err := paper.RenderManuscript(ctx, ctx.Repo.Repository, ctx.Repo.CommitID, &paper.Manuscript{Metadata: meta, Body: []byte(body)}, nil, refs)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	renderManuscriptPreview(ctx, refs, meta, rendered.HTML)
}

func renderManuscriptPreview(ctx *context.Context, refs []*paper.ReadingReference, meta paper.Metadata, body template.HTML) {
	ctx.Data["PaperMeta"] = meta
	ctx.Data["PaperBody"] = body
	ctx.Data["References"] = refs
	ctx.HTML(http.StatusOK, "repo/editor/manuscript_preview")
}
