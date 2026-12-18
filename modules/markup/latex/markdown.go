// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package latex

import (
	"regexp"
	"strings"
)

var (
	validCitation = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,63}(\+p[1-9][0-9]{0,8})?$`)
	escape        = strings.NewReplacer(
		"&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "&#92;", "`", "&#96;",
		"[", "&#91;", "]", "&#93;", "{", "&#123;", "}", "&#125;", "#", "&#35;",
		"*", "&#42;", "_", "&#95;", "|", "&#124;", "$", "&#36;", "~", " ",
		"://", ":\u200b//",
	)
	blockMarker = regexp.MustCompile(`(?m)^([0-9]{1,9}[.)]|[-+=]+|:)([ \t\n]|$)`)
	headings    = map[string]string{
		"chapter": "# ", "section": "## ", "subsection": "### ",
		"subsubsection": "#### ", "paragraph": "##### ", "subparagraph": "###### ",
	}
)

func literal(text string) string {
	return blockMarker.ReplaceAllString(escape.Replace(text), "$1\u200b$2")
}

// ToMarkdown produces a reading preview, leaving the source and metadata untouched.
func ToMarkdown(source string) string {
	return WithCitations(source, nil)
}

func WithCitations(source string, citations map[string]int) string {
	body := cleanSource(source)
	if _, article, ok := strings.Cut(body, `\begin{document}`); ok {
		body = article
	}
	body, _, _ = strings.Cut(body, `\end{document}`)
	md := render(body, 0, citations)
	// The Markdown postprocessor turns double brackets into wiki links and images.
	return strings.ReplaceAll(md, "&#91;&#91;", "&#91;\u200b&#91;")
}

type parser struct {
	input
	out       strings.Builder
	depth     int
	lists     []string
	citations map[string]int
}

func render(source string, depth int, citations map[string]int) string {
	if depth >= maxDepth {
		return literal(source)
	}
	p := parser{input: input(source), depth: depth, citations: citations}
	for p.input != "" {
		switch p.input[0] {
		case '\\':
			p.control(p.command())
		case '$':
			marker := "$"
			if strings.HasPrefix(string(p.input), "$$") {
				marker = "$$"
			}
			p.input = p.input[len(marker):]
			p.formula(marker, marker, "")
		default:
			i := strings.IndexAny(string(p.input), "\\$")
			if i == -1 {
				i = len(p.input)
			}
			p.out.WriteString(literal(string(p.input[:i])))
			p.input = p.input[i:]
		}
	}
	return strings.TrimSpace(p.out.String())
}

func (p *parser) block(text string) {
	p.out.WriteString("\n\n")
	p.out.WriteString(text)
	p.out.WriteString("\n\n")
}

func (p *parser) argument() string {
	return render(p.group('{'), p.depth+1, p.citations)
}

func (p *parser) control(command string) {
	name := strings.TrimSuffix(command, "*")
	if prefix, ok := headings[name]; ok {
		p.group('[')
		p.block(prefix + p.argument())
		return
	}
	switch name {
	case "begin", "end":
		p.environment(p.group('{'), name == "begin")
	case "(", "[":
		if name == "(" {
			p.formula(`\(`, `\)`, "")
		} else {
			p.formula(`\[`, `\]`, "")
		}
	case "textbf", "emph", "textit":
		decoration := "*"
		if name == "textbf" {
			decoration = "**"
		}
		p.out.WriteString(decoration + p.argument() + decoration)
	case "texttt":
		text := strings.ReplaceAll(p.group('{'), "`", "ˋ")
		p.out.WriteString("` " + strings.ReplaceAll(text, "\n", " ") + " `")
	case "textnormal", "textsc", "textrm", "textsf", "mbox", "underline":
		p.out.WriteString(p.argument())
	case "caption":
		p.group('[')
		p.block("*" + p.argument() + "*")
	case "href":
		p.group('{')
		p.out.WriteString(p.argument())
	case "url", "includegraphics":
		p.group('[')
		p.out.WriteString(literal(p.group('{')))
	case "cite", "citep", "citet", "parencite", "textcite":
		var notes []string
		for range 2 {
			if note := p.group('['); note != "" {
				notes = append(notes, literal(note))
			}
		}
		for key := range strings.SplitSeq(p.group('{'), ",") {
			key = strings.TrimSpace(key)
			base, _, _ := strings.Cut(key, "+")
			if p.citations[base] != 0 && validCitation.MatchString(key) {
				p.out.WriteString("[@" + key + "]")
			} else {
				p.out.WriteString("&#91;" + literal(key) + "&#93;")
			}
		}
		if len(notes) != 0 {
			p.out.WriteString(" (" + strings.Join(notes, ", ") + ")")
		}
	case "label", "ref", "eqref", "autoref", "pageref", "bibitem":
		var parts []string
		for range 2 {
			if note := p.group('['); note != "" {
				parts = append(parts, literal(note))
			}
		}
		parts = append(parts, literal(p.group('{')))
		if name == "bibitem" {
			p.out.WriteString("\n\n")
		}
		p.out.WriteString("&#91;" + strings.Join(parts, ", ") + "&#93;")
	case "item":
		p.out.WriteByte('\n')
		if len(p.lists) != 0 {
			p.out.WriteString(strings.Repeat("    ", len(p.lists)-1))
			p.out.WriteString(p.lists[len(p.lists)-1])
		} else {
			p.out.WriteString("- ")
		}
		if label := p.group('['); label != "" {
			p.out.WriteString("**" + literal(label) + "** ")
		}
		p.input = input(strings.TrimLeft(string(p.input), " \t\n"))
	case "maketitle", "centering", "noindent", "tableofcontents":
	case "title", "author", "abstract", "date", "documentclass", "usepackage", "bibliographystyle":
		p.group('[')
		p.group('{')
	case "\\", "newline", "linebreak":
		p.out.WriteString("  \n")
	case "par", "newpage", "clearpage", "medskip", "smallskip", "bigskip":
		p.out.WriteString("\n\n")
	case " ", ",", ";", "quad", "qquad":
		p.out.WriteByte(' ')
	case "%", "&", "#", "_", "$", "{", "}":
		p.out.WriteString(literal(name))
	case "LaTeX", "TeX":
		p.out.WriteString(name)
	default:
		p.out.WriteString(literal("\\" + command))
	}
}

func (p *parser) environment(env string, begin bool) {
	name := strings.TrimSuffix(env, "*")
	if !begin {
		if (name == "itemize" || name == "enumerate" || name == "description") && len(p.lists) > 0 {
			p.lists = p.lists[:len(p.lists)-1]
		}
		p.out.WriteString("\n\n")
		return
	}
	end := `\end{` + env + "}"
	switch name {
	case "abstract":
		p.until(end)
	case "itemize", "enumerate", "description":
		p.group('[')
		if len(p.lists) < maxDepth {
			marker := "- "
			if name == "enumerate" {
				marker = "1. "
			}
			p.lists = append(p.lists, marker)
		}
		p.out.WriteByte('\n')
	case "equation", "displaymath", "align", "gather", "multline":
		p.formula(`\begin{`+env+"}", end, name)
	case "tabular":
		p.group('[')
		p.group('{')
		body, _ := p.until(end)
		p.block(table(body, p.depth+1, p.citations))
	case "table", "figure":
		p.group('[')
		p.out.WriteString("\n\n")
	case "thebibliography":
		p.group('{')
		p.out.WriteString("\n\n")
	default:
		p.out.WriteString("\n\n")
	}
}
