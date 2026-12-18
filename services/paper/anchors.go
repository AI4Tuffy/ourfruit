// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"html/template"
	"strconv"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/renderhelper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/latex"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

type RenderedManuscript struct {
	HTML     template.HTML
	Headings []*markup.TocHeadingItem
	Anchors  map[string]string
	Passages []string
}

func standaloneImage(img *goquery.Selection) bool {
	if img.HasClass("emoji") || img.ParentsFiltered("figure,table,h1,h2,h3,h4,h5,h6").Length() != 0 {
		return false
	}
	node := img.Get(0)
	if node.Parent != nil && node.Parent.Data == "a" {
		node = node.Parent
	}
	for child := node.Parent.FirstChild; child != nil; child = child.NextSibling {
		if child != node && (child.Type == html.TextNode && strings.TrimSpace(child.Data) != "" || child.Type == html.ElementNode && child.Data != "br") {
			return false
		}
	}
	return true
}

func (m Metadata) ReadingMarkdown(source string) string {
	if m.BodyFormat == BodyFormatLaTeX {
		return latex.ToMarkdown(util.NormalizeStringEOL(source))
	}
	return source
}

func RenderBody(rctx *markup.RenderContext, meta Metadata, source string, refs []*ReadingReference) (template.HTML, error) {
	keys := make(map[string]int)
	for i, ref := range refs {
		if ref.CiteKey == "" {
			continue
		}
		if _, duplicate := keys[ref.CiteKey]; duplicate {
			keys[ref.CiteKey] = 0
		} else {
			keys[ref.CiteKey] = i + 1
		}
	}
	rctx.RenderOptions.Citations = keys
	if meta.BodyFormat == BodyFormatLaTeX {
		source = latex.WithCitations(util.NormalizeStringEOL(source), keys)
	}
	return markdown.RenderString(rctx, util.NormalizeStringEOL(source))
}

func RenderManuscript(ctx context.Context, repo *repo_model.Repository, commit string, manuscript *Manuscript, counts map[string]int64, refs []*ReadingReference) (*RenderedManuscript, error) {
	rctx := renderhelper.NewRenderContextRepoFile(ctx, repo, renderhelper.RepoFileOptions{CurrentRefSubURL: "commit/" + commit}).WithRelativePath(ManuscriptPath)
	markupHTML, err := RenderBody(rctx, manuscript.Metadata, string(manuscript.Body), refs)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(markupHTML)))
	if err != nil {
		return nil, err
	}
	result := &RenderedManuscript{Headings: rctx.TocHeadingItems, Anchors: make(map[string]string)}
	doc.Find("p").Each(func(_ int, el *goquery.Selection) {
		text := strings.Join(strings.Fields(el.Text()), " ")
		if text == "" || el.ParentsFiltered("table, figure, .footnotes").Length() != 0 {
			return
		}
		result.Passages = append(result.Passages, text)
		id := "paper-passage-" + strconv.Itoa(len(result.Passages))
		if _, exists := el.Attr("id"); exists {
			el.PrependHtml(`<span id="` + id + `"></span>`)
		} else {
			el.SetAttr("id", id)
		}
	})
	serial := map[string]int{}
	doc.Find("h1[id],h2[id],h3[id],h4[id],h5[id],h6[id],table,figure,img").Each(func(_ int, el *goquery.Selection) {
		kind := "section"
		switch el.Get(0).Data {
		case "table":
			kind = "table"
		case "img":
			if !standaloneImage(el) {
				return
			}
			fallthrough
		case "figure":
			kind = "figure"
		}
		id, _ := el.Attr("id")
		if id == "" {
			serial[kind]++
			id = "paper-" + kind + "-" + strconv.Itoa(serial[kind])
			el.SetAttr("id", id)
		}
		result.Anchors[id] = kind
		el.SetAttr("data-paper-anchor", kind)
		if n := counts[id]; n > 0 {
			el.SetAttr("data-discussion-count", strconv.FormatInt(n, 10))
		}
	})
	bodyHTML, err := doc.Find("body").Html()
	if err != nil {
		return nil, err
	}
	result.HTML = template.HTML(bodyHTML)
	return result, nil
}
