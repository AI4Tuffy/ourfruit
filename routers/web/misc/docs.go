// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package misc

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/AI4Tuffy/ourfruit/docs/guide"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

const (
	tplDocsHome templates.TplName = "docs/home"
	tplDocsPage templates.TplName = "docs/page"
)

type docsHeading struct {
	Fragment string
	Text     string
}

func Docs(ctx *context.Context) {
	docs := guide.For(ctx.Locale.Language())
	ctx.Data["Title"] = ctx.Tr("docs.title")
	ctx.Data["PageIsDocs"] = true
	ctx.Data["DocsGuide"] = docs
	if keyword := ctx.FormTrim("q"); keyword != "" {
		ctx.Data["Keyword"] = keyword
		ctx.Data["DocsResults"] = docs.Search(keyword)
	}
	ctx.HTML(http.StatusOK, tplDocsHome)
}

func DocsPage(ctx *context.Context) {
	docs := guide.For(ctx.Locale.Language())
	page := docs.Lookup(ctx.PathParam("page"))
	if page == nil {
		ctx.NotFound()
		return
	}
	rctx := markup.NewRenderContext(ctx).WithMetas(markup.ComposeSimpleDocumentMetas()).WithEnableHeadingIDGeneration(true)
	rctx.TocShowInSection = markup.TocShowInSidebar
	content, err := markdown.RenderString(rctx, docsLinks(docs, page.Markdown))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	var headings []docsHeading
	for _, heading := range rctx.TocHeadingItems {
		if heading.HeadingLevel == 2 {
			headings = append(headings, docsHeading{Fragment: strings.TrimPrefix(heading.AnchorID, "user-content-"), Text: heading.InnerText})
		}
	}
	ctx.Data["Title"] = page.Title
	ctx.Data["PageIsDocs"] = true
	ctx.Data["DocsGuide"] = docs
	ctx.Data["DocsPage"] = page
	ctx.Data["DocsContent"] = content
	ctx.Data["DocsHeadings"] = headings
	ctx.HTML(http.StatusOK, tplDocsPage)
}

var docsRelativeLink = regexp.MustCompile(`\[([^\]\n]*)\]\(([^)\s:#/][^)\s:#]*)(#[^)\s]*)?\)`)

func docsLinks(docs *guide.Guide, markdown string) string {
	return docsRelativeLink.ReplaceAllStringFunc(markdown, func(link string) string {
		match := docsRelativeLink.FindStringSubmatch(link)
		label, target, fragment := match[1], match[2], match[3]
		if slug, ok := strings.CutSuffix(target, ".md"); ok && docs.Lookup(slug) != nil {
			return "[" + label + "](" + setting.AppSubURL + "/-/docs/" + slug + fragment + ")"
		}
		return label // Only the guides are available outside the private repository.
	})
}
