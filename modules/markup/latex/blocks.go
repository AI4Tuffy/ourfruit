// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package latex

import (
	"regexp"
	"strings"
)

var (
	labels        = regexp.MustCompile(`\\label\s*\{([^{}]+)\}`)
	unsafeFormula = regexp.MustCompile(`\\(?:includegraphics|href|url|html\w*|input|include|write|openout|def|gdef|edef|xdef|newcommand|renewcommand|providecommand)\b|<[/!?a-zA-Z][^<>]*>|\]\(|\[\[`)
)

// Stay within the existing KaTeX limit and keep malformed math inside literal prose.
func (p *parser) formula(open, closeMarker, env string) {
	body, found := p.until(closeMarker)
	if !found || len(body) > 9900 || strings.ContainsAny(body, "`") || strings.Contains(body, "$$") || unsafeFormula.MatchString(body) {
		p.out.WriteString(literal(open + body))
		if found {
			p.out.WriteString(literal(closeMarker))
		}
		return
	}
	refs := labels.FindAllStringSubmatch(body, -1)
	body = strings.TrimSpace(labels.ReplaceAllString(body, ""))
	switch env {
	case "align":
		body = `\begin{aligned}` + body + `\end{aligned}`
	case "gather", "multline":
		body = `\begin{gathered}` + body + `\end{gathered}`
	}
	if open == "$" || open == `\(` {
		p.out.WriteString("$`" + strings.ReplaceAll(body, "\n", " ") + "`$")
	} else {
		p.block("$$\n" + body + "\n$$")
	}
	for _, ref := range refs {
		p.out.WriteString("&#91;" + literal(ref[1]) + "&#93;")
	}
}

var tableRules = regexp.MustCompile(`\\(?:hline|toprule|midrule|bottomrule)\b|\\cline\{[^{}]*\}`)

func table(source string, depth int, citations map[string]int) string {
	rows := strings.SplitSeq(tableRules.ReplaceAllString(source, ""), `\\`)
	var out strings.Builder
	for row := range rows {
		row = strings.TrimSpace(row)
		if row == "" {
			continue
		}
		start, columns := 0, 0
		first := out.Len() == 0
		out.WriteString("| ")
		for i := 0; i <= len(row); i++ {
			if i < len(row) && (row[i] != '&' || i > 0 && row[i-1] == '\\') {
				continue
			}
			cell := render(strings.TrimSpace(row[start:i]), depth, citations)
			cell = strings.ReplaceAll(cell, "\n", " ")
			out.WriteString(strings.ReplaceAll(cell, "|", `\|`))
			out.WriteString(" | ")
			start, columns = i+1, columns+1
			if columns > 128 {
				return literal(source)
			}
		}
		out.WriteByte('\n')
		if first {
			out.WriteString("|" + strings.Repeat(" --- |", columns) + "\n")
		}
	}
	return out.String()
}
