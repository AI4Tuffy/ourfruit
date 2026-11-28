// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package highlight

import "html/template"

// NumberedLine is a highlighted source line with its line number
type NumberedLine struct {
	Num              int
	FormattedContent template.HTML
}

// RenderNumberedLines highlights the whole code block (multi-line tokens need it) and splits it into the given line numbers
func RenderNumberedLines(filename string, lineNums []int, code string) []*NumberedLine {
	highlighted := UnsafeSplitHighlightedLines(RenderCodeByLexer(DetectChromaLexerByFileName(filename, ""), code))
	// highlighting drops the last "\n", so there may be fewer lines than lineNums
	lines := make([]*NumberedLine, min(len(highlighted), len(lineNums)))
	for i := range lines {
		lines[i] = &NumberedLine{Num: lineNums[i], FormattedContent: template.HTML(highlighted[i])}
	}
	return lines
}
