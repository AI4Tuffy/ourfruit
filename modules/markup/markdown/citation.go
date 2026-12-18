// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package markdown

import (
	"regexp"
	"strconv"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var inlineCitation = regexp.MustCompile(`^\[@([a-zA-Z0-9][a-zA-Z0-9._:-]{0,63})(?:\+p([1-9][0-9]{0,8}))?\]`)

type citationParser map[string]int

func (citationParser) Trigger() []byte { return []byte{'['} }

func (c citationParser) Parse(_ ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	line, _ := reader.PeekLine()
	if pc.IsInLinkLabel() || len(line) < 4 || line[1] != '@' {
		return nil
	}
	match := inlineCitation.FindSubmatch(line)
	if match == nil || len(line) > len(match[0]) && line[len(match[0])] == '(' {
		return nil
	}
	number := c[string(match[1])]
	if number == 0 {
		return nil
	}
	reader.Advance(len(match[0]))
	n := strconv.Itoa(number)
	link := ast.NewLink()
	link.Destination = []byte("#paper-ref-" + n)
	if len(match[2]) > 0 {
		link.Destination = append(link.Destination, "-p"...)
		link.Destination = append(link.Destination, match[2]...)
	}
	link.AppendChild(link, ast.NewString([]byte("["+n+"]")))
	return link
}
