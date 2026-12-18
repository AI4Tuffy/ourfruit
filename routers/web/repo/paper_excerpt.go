// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"html/template"
	"path"
	"sort"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/renderhelper"
	"github.com/AI4Tuffy/ourfruit/modules/htmlutil"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v4"
)

type paperExcerpt struct {
	path     string
	ctx      *context.Context
	ref      string
	raw      string
	offsets  []int
	metadata []*yaml.Node
	format   string
	bodyLine int
	blocks   []paperExcerptBlock
}

type paperExcerptBlock struct {
	heading string
	first   int
	last    int
	header  int // Context lines needed for a partial table or fenced block.
}

func newPaperExcerpt(ctx *context.Context, raw, path, sha string) *paperExcerpt {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	e := &paperExcerpt{
		ctx:     ctx,
		path:    path,
		ref:     ctx.Repo.RefTypeNameSubURL(),
		raw:     raw,
		offsets: make([]int, 1, strings.Count(raw, "\n")+2),
	}
	if sha != "" {
		e.ref = "commit/" + sha
	}
	for line := range strings.SplitAfterSeq(raw, "\n") {
		e.offsets = append(e.offsets, e.offsets[len(e.offsets)-1]+len(line))
	}

	var meta yaml.Node
	body, err := paper.ExtractManuscriptMetadata([]byte(raw), &meta)
	if err == nil && len(meta.Content) > 0 && meta.Content[0].Kind == yaml.MappingNode {
		e.metadata = meta.Content[0].Content
		for i := 0; i < len(e.metadata); i += 2 {
			if e.metadata[i].Value == "body_format" {
				e.format = e.metadata[i+1].Value
			}
		}
	}
	lineAt := func(pos int) int {
		return sort.Search(len(e.offsets), func(i int) bool { return e.offsets[i] > len(raw)-len(body)+pos })
	}
	e.bodyLine = lineAt(0)
	if e.format == paper.BodyFormatLaTeX {
		return e
	}

	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(body))
	var heading string
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		block := paperExcerptBlock{heading: heading}
		switch node := n.(type) {
		case *ast.Heading:
			var title strings.Builder
			_ = ast.Walk(node, func(part ast.Node, entering bool) (ast.WalkStatus, error) {
				if t, ok := part.(*ast.Text); ok && entering {
					title.Write(t.Value(body))
				}
				return ast.WalkContinue, nil
			})
			heading = title.String()
			block.heading = heading
			block.first = lineAt(node.Pos())
		case *extast.Table:
			block.first = lineAt(node.FirstChild().Pos())
			block.last = block.first + node.ChildCount()
			block.header = 2
		case *ast.FencedCodeBlock:
			block.first = lineAt(node.Pos())
			block.last = block.first + node.Lines().Len() + 1
			block.header = 1
		default:
			continue
		}
		e.blocks = append(e.blocks, block)
	}
	return e
}

func (e *paperExcerpt) blockAt(line int) paperExcerptBlock {
	i := sort.Search(len(e.blocks), func(i int) bool { return e.blocks[i].first > line })
	if i == 0 {
		return paperExcerptBlock{}
	}
	return e.blocks[i-1]
}

func (e *paperExcerpt) heading(line int) string {
	if line < e.bodyLine {
		return e.ctx.Locale.TrString("repo.paper.manuscript_details")
	}
	return e.blockAt(line).heading
}

func paperFieldValue(node *yaml.Node) string {
	if len(node.Content) == 0 {
		return node.Value
	}
	values := make([]string, 0, len(node.Content))
	for _, child := range node.Content {
		values = append(values, paperFieldValue(child))
	}
	return strings.Join(values, " · ")
}

func (e *paperExcerpt) render(first, last int) (template.HTML, error) {
	last = min(last, len(e.offsets)-1)
	if first < 1 || first > last {
		return "", nil
	}
	var out htmlutil.HTMLBuilder
	if first < e.bodyLine {
		fields := map[string]string{
			"title":       "repo.paper.title",
			"authors":     "repo.issues.author",
			"abstract":    "repo.paper.abstract",
			"references":  "repo.paper.references",
			"body_format": "repo.paper.body_format",
		}
		for i := 0; i < len(e.metadata); i += 2 {
			key := e.metadata[i]
			// YAML line numbers exclude the opening separator.
			end := e.bodyLine - 2
			if i+2 < len(e.metadata) {
				end = e.metadata[i+2].Line
			}
			if key.Line+1 > last || end < first {
				continue
			}
			name := key.Value
			if tr, ok := fields[name]; ok {
				name = e.ctx.Locale.TrString(tr)
			}
			out.WriteFormatf("<p><strong>%s</strong> %s</p>", name, paperFieldValue(e.metadata[i+1]))
		}
		first = e.bodyLine
	}
	if first > last {
		return out.HTMLString(), nil
	}

	var prefix string
	if block := e.blockAt(first); first <= block.last {
		start := block.first - 1
		prefix = e.raw[e.offsets[start]:e.offsets[min(first-1, start+block.header)]]
	}
	if block := e.blockAt(last); block.header == 2 && last == block.first {
		last++ // Include the separator when only the column labels changed.
	}
	source := e.raw[e.offsets[first-1]:e.offsets[last]]
	if strings.TrimSpace(source) != "" {
		rctx := renderhelper.NewRenderContextRepoFile(e.ctx, e.ctx.Repo.Repository, renderhelper.RepoFileOptions{
			CurrentRefSubURL: e.ref,
			CurrentTreePath:  path.Dir(e.path),
		}).WithRelativePath(e.path)
		meta := paper.Metadata{BodyFormat: e.format}
		content, err := markdown.RenderString(rctx, meta.ReadingMarkdown(prefix+source))
		if err != nil {
			return "", err
		}
		out.WriteHTML(content)
	}
	return out.HTMLString(), nil
}
