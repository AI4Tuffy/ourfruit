// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"html/template"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/services/context"

	"github.com/PuerkitoBio/goquery"
	"github.com/sergi/go-diff/diffmatchpatch"
	"golang.org/x/net/html"
)

type paperComparison struct {
	Before, After  template.HTML
	Comparable     bool
	Count          int
	Added, Removed bool
}

func renderPaperComparison(ctx *context.Context, before, after *manuscriptPreview) (*paperComparison, error) {
	render := func(doc *manuscriptPreview, scope string) (template.HTML, error) {
		if doc.Revision != nil {
			scope = doc.Label
		}
		return ctx.RenderToHTML("paper/pull_preview_pane", map[string]any{
			"Doc": doc, "AnchorScope": scope, "RepoLink": ctx.Repo.RepoLink,
		})
	}
	left, err := render(before, "base")
	if err != nil {
		return nil, err
	}
	right, err := render(after, "head")
	if err != nil {
		return nil, err
	}
	comparison := &paperComparison{Before: left, After: right}
	if before.Missing || before.TooLarge || after.Missing || after.TooLarge {
		return comparison, nil
	}
	return comparison, comparison.highlight(before.CommitID, after.CommitID)
}

type comparisonBlock struct {
	element *goquery.Selection
	text    string
}

type comparisonPane struct {
	body   *goquery.Selection
	blocks []comparisonBlock
	lines  strings.Builder
}

func parseComparisonPane(content template.HTML, commit string) (*comparisonPane, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(content)))
	if err != nil {
		return nil, err
	}
	pane := &comparisonPane{body: doc.Find("body")}
	add := func(el *goquery.Selection) {
		text := el.Text()
		pane.blocks = append(pane.blocks, comparisonBlock{element: el, text: text})
		pane.lines.WriteString(goquery.NodeName(el))
		pane.lines.WriteString(strconv.Quote(text))
		// Relative links include the current commit even when the destination is unchanged.
		el.Find("a, img").Each(func(_ int, link *goquery.Selection) {
			target := link.AttrOr("href", link.AttrOr("src", ""))
			pane.lines.WriteString(strconv.Quote(strings.ReplaceAll(target, "/"+commit+"/", "/")))
		})
		pane.lines.WriteByte('\n')
	}
	pane.body.Find(".paper-heading h1, .paper-byline, .paper-abstract p, .paper-manuscript > *, .paper-references > ol > li").Each(func(_ int, el *goquery.Selection) {
		switch goquery.NodeName(el) {
		case "table":
			el.Find("th, td").Each(func(_ int, cell *goquery.Selection) { add(cell) })
		case "ul", "ol":
			el.ChildrenFiltered("li").Each(func(_ int, item *goquery.Selection) { add(item) })
		default:
			add(el)
		}
	})
	return pane, nil
}

func (c *paperComparison) highlight(beforeCommit, afterCommit string) error {
	before, err := parseComparisonPane(c.Before, beforeCommit)
	if err != nil {
		return err
	}
	after, err := parseComparisonPane(c.After, afterCommit)
	if err != nil {
		return err
	}
	c.Comparable = true
	dmp := diffmatchpatch.New()
	dmp.DiffTimeout = 100 * time.Millisecond
	left, right, _ := dmp.DiffLinesToRunes(before.lines.String(), after.lines.String())
	edits := dmp.DiffMainRunes(left, right, false)
	for len(edits) > 0 {
		take := func(op diffmatchpatch.Operation) int {
			if len(edits) == 0 || edits[0].Type != op {
				return 0
			}
			n := utf8.RuneCountInString(edits[0].Text)
			edits = edits[1:]
			return n
		}
		if same := take(diffmatchpatch.DiffEqual); same > 0 {
			before.blocks, after.blocks = before.blocks[same:], after.blocks[same:]
			continue
		}
		deleted, inserted := take(diffmatchpatch.DiffDelete), take(diffmatchpatch.DiffInsert)
		c.Count++
		c.markGroup(before.blocks[:deleted], after.blocks[:inserted])
		before.blocks, after.blocks = before.blocks[deleted:], after.blocks[inserted:]
	}
	if c.Count == 0 {
		return nil
	}
	for pane, target := range map[*comparisonPane]*template.HTML{before: &c.Before, after: &c.After} {
		content, err := pane.body.Html()
		if err != nil {
			return err
		}
		*target = template.HTML(content)
	}
	return nil
}

func (c *paperComparison) markGroup(left, right []comparisonBlock) {
	group := strconv.Itoa(c.Count)
	for i := range max(len(left), len(right)) {
		if i < len(left) && i < len(right) && left[i].canCompareText(right[i]) {
			dmp := diffmatchpatch.New()
			dmp.DiffTimeout = 10 * time.Millisecond
			edits := dmp.DiffCleanupSemantic(dmp.DiffMain(left[i].text, right[i].text, false))
			if left[i].markText(edits, diffmatchpatch.DiffDelete, group) {
				c.Removed = true
			}
			if right[i].markText(edits, diffmatchpatch.DiffInsert, group) {
				c.Added = true
			}
			continue
		}
		if i < len(left) {
			left[i].element.SetAttr("data-paper-change", group)
			c.Removed = true
		}
		if i < len(right) {
			right[i].element.SetAttr("data-paper-change", group)
			c.Added = true
		}
	}
}

func (b comparisonBlock) canCompareText(other comparisonBlock) bool {
	tag := goquery.NodeName(b.element)
	return tag == goquery.NodeName(other.element) && tag != "pre" && b.text != other.text &&
		len(b.text)+len(other.text) <= 8*1024 && !b.element.Is(".paper-references li") &&
		b.element.Find("img, .math").Length() == 0 && other.element.Find("img, .math").Length() == 0
}

// Project edits onto the original text nodes to keep links, emphasis and anchors intact.
func (b comparisonBlock) markText(edits []diffmatchpatch.Diff, side diffmatchpatch.Operation, group string) bool {
	var nodes []*html.Node
	for n := range b.element.Get(0).Descendants() {
		if n.Type == html.TextNode && n.Data != "" {
			nodes = append(nodes, n)
		}
	}
	changed := false
	for _, edit := range edits {
		if edit.Type != side && edit.Type != diffmatchpatch.DiffEqual {
			continue
		}
		for remaining := len(edit.Text); remaining > 0; {
			n := nodes[0]
			size := min(remaining, len(n.Data))
			part := &html.Node{Type: html.TextNode, Data: n.Data[:size]}
			if edit.Type == side {
				mark := &html.Node{Type: html.ElementNode, Data: "mark", Attr: []html.Attribute{{Key: "data-paper-change", Val: group}}}
				mark.AppendChild(part)
				part = mark
				changed = true
			}
			n.Parent.InsertBefore(part, n)
			remaining -= size
			n.Data = n.Data[size:]
			if n.Data == "" {
				n.Parent.RemoveChild(n)
				nodes = nodes[1:]
			}
		}
	}
	return changed
}
