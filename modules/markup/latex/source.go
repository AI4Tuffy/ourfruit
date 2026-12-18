// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

// Package latex reads common article syntax without executing TeX or expanding macros.
package latex

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxSourceSize = 1024 * 1024
	maxDepth      = 16
)

type input string

func cleanSource(source string) string {
	if len(source) > MaxSourceSize {
		end := MaxSourceSize
		for end > 0 && !utf8.RuneStart(source[end]) {
			end--
		}
		source = source[:end] + "…"
	}
	source = strings.TrimPrefix(strings.ToValidUTF8(source, "�"), "\ufeff")
	var out strings.Builder
	for line := range strings.SplitSeq(source, "\n") {
		for i := 0; i < len(line); i++ {
			if line[i] == '\\' {
				i++
			} else if line[i] == '%' {
				line = line[:i]
				break
			}
		}
		out.WriteString(strings.TrimSpace(line))
		out.WriteByte('\n')
	}
	return strings.TrimSpace(out.String())
}

func (s *input) command() string {
	src := string(*s)[1:]
	n := 0
	for n < len(src) && ('a' <= src[n] && src[n] <= 'z' || 'A' <= src[n] && src[n] <= 'Z') {
		n++
	}
	if n == 0 {
		_, n = utf8.DecodeRuneInString(src)
	} else if n < len(src) && src[n] == '*' {
		n++
	}
	*s = input(src[n:])
	return src[:n]
}

func (s *input) group(open byte) string {
	src := strings.TrimLeft(string(*s), " \t\n")
	if len(src) == 0 || src[0] != open {
		return ""
	}
	closeChar := byte('}')
	if open == '[' {
		closeChar = ']'
	}
	depth := 1
	for i := 1; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case open:
			depth++
		case closeChar:
			depth--
			if depth == 0 {
				*s = input(src[i+1:])
				return src[1:i]
			}
		}
	}
	*s = "" // unfinished groups are common in live previews
	return src[1:]
}

func (s *input) until(end string) (string, bool) {
	src := string(*s)
	for i := 0; i < len(src); i++ {
		if strings.HasPrefix(src[i:], end) {
			*s = input(src[i+len(end):])
			return src[:i], true
		}
		if src[i] == '\\' {
			i++
		}
	}
	*s = ""
	return src, false
}

var authorSeparator = regexp.MustCompile(`\\(?:and|And|AND)\b`)

// Details extracts plain text for the form. The original document remains editable.
func Details(source string) (title string, authors []string, abstract string) {
	s := input(cleanSource(source))
	for s != "" {
		start := strings.IndexByte(string(s), '\\')
		if start == -1 {
			break
		}
		s = s[start:]
		name := strings.TrimSuffix(s.command(), "*")
		switch name {
		case "begin":
			if s.group('{') == "abstract" {
				body, _ := s.until(`\end{abstract}`)
				abstract = fieldText(body, 0)
			}
		case "title", "author", "abstract":
			s.group('[')
			body := s.group('{')
			switch name {
			case "title":
				title = fieldText(body, 0)
			case "abstract":
				abstract = fieldText(body, 0)
			case "author":
				for _, author := range authorSeparator.Split(body, -1) {
					first, _, _ := strings.Cut(author, `\\`)
					if text := fieldText(first, 0); text != "" {
						authors = append(authors, text)
					}
				}
			}
		}
	}
	return title, authors, abstract
}

func fieldText(text string, depth int) string {
	if depth == maxDepth {
		return text
	}
	var out strings.Builder
	s := input(text)
	for s != "" {
		idx := strings.IndexByte(string(s), '\\')
		if idx == -1 {
			out.WriteString(string(s))
			break
		}
		out.WriteString(string(s[:idx]))
		s = s[idx:]
		name := s.command()
		switch name {
		case "thanks", "email", "affiliation", "inst", "textsuperscript", "orcidlink", "label":
			s.group('{')
		case "textbf", "textit", "emph", "texttt", "textrm", "textsc", "textnormal", "mbox":
			out.WriteString(fieldText(s.group('{'), depth+1))
		case "&", "%", "$", "_", "#", "{", "}":
			out.WriteString(name)
		case "\\", "newline", "par":
			out.WriteByte(' ')
		default:
			out.WriteString("\\" + name)
		}
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(out.String(), "~", " ")), " ")
}
