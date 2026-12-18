// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/modules/util"

	"go.yaml.in/yaml/v4"
)

const (
	ManuscriptImportMaxSize = 8 * 1024 * 1024
	manuscriptBodyMaxSize   = 1024 * 1024
	documentXMLMaxSize      = 16 * 1024 * 1024
)

var (
	ErrManuscriptImportTooLarge = errors.New("manuscript import exceeds size limit")
	ErrManuscriptImportEmpty    = errors.New("no manuscript text found")
	plainBlockMarker            = regexp.MustCompile(`^(?:[-+=]+|[0-9]{1,9}[.)])(?:[ \t]|$)`)
	plainTextEscapes            = strings.NewReplacer(
		"\\", "\\\\", "&", "&amp;", "<", "&lt;", ">", "&gt;",
		"[", "\\[", "*", "\\*", "_", "\\_", "`", "\\`", "|", "\\|", "#", "\\#", "~", "\\~",
	)
)

// ImportManuscript returns only editable text. The form owns the title, authors and other metadata.
func ImportManuscript(format string, data []byte) (string, error) {
	if len(data) > ManuscriptImportMaxSize {
		return "", ErrManuscriptImportTooLarge
	}
	var body string
	format = strings.ToLower(format)
	switch format {
	case "docx":
		var err error
		body, err = importWordDocument(data)
		if err != nil {
			return "", err
		}
	case "tex", "txt", "md", "markdown":
		if !utf8.Valid(data) || bytes.IndexFunc(data, func(r rune) bool {
			return unicode.IsControl(r) && r != '\t' && r != '\r' && r != '\n'
		}) >= 0 {
			return "", util.ErrInvalidArgument
		}
		body = strings.TrimPrefix(string(data), "\ufeff")
		if len(body) > manuscriptBodyMaxSize {
			return "", ErrManuscriptImportTooLarge
		}
		if format == "tex" {
			if strings.TrimSpace(body) == "" {
				return "", ErrManuscriptImportEmpty
			}
			return body, nil
		}
		body = util.NormalizeStringEOL(body)
		if format == "txt" {
			body = plainTextMarkdown(body)
		} else if startsWithYAMLFrontmatter([]byte(body)) {
			var doc yaml.Node
			if raw, err := ExtractManuscriptMetadata([]byte(body), &doc); err == nil && len(doc.Content) == 1 && doc.Content[0].Kind == yaml.MappingNode {
				body = strings.TrimLeft(string(raw), "\n")
			}
		}
	default:
		return "", util.ErrInvalidArgument
	}
	if strings.TrimSpace(body) == "" {
		return "", ErrManuscriptImportEmpty
	}
	if trimmed := strings.TrimLeftFunc(body, unicode.IsSpace); startsWithYAMLFrontmatter([]byte(trimmed)) {
		body = body[:len(body)-len(trimmed)] + "\\" + trimmed
	}
	if len(body) > manuscriptBodyMaxSize {
		return "", ErrManuscriptImportTooLarge
	}
	return body, nil
}

func plainTextMarkdown(text string) string {
	var out strings.Builder
	first, previousText := true, false
	for line := range strings.SplitSeq(text, "\n") {
		content := strings.TrimLeft(line, " \t")
		if !first {
			if previousText && content != "" {
				out.WriteString("  ") // Markdown hard break between consecutive lines
			}
			out.WriteByte('\n')
		}
		first, previousText = false, content != ""
		if content == "" {
			continue
		}
		indent := line[:len(line)-len(content)]
		if len(indent) >= 4 || strings.ContainsRune(indent, '\t') {
			out.WriteString("&#32;") // keep indented prose out of code blocks
			indent = indent[1:]
		}
		out.WriteString(indent)
		if plainBlockMarker.MatchString(content) {
			marker := strings.TrimLeft(content, "0123456789")
			out.WriteString(content[:len(content)-len(marker)])
			out.WriteByte('\\')
			content = marker
		}
		out.WriteString(plainTextEscapes.Replace(content))
	}
	return out.String()
}

func importWordDocument(data []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", util.ErrInvalidArgument
	}
	var document *zip.File
	for _, f := range z.File {
		if f.Name != "word/document.xml" {
			continue
		}
		if document != nil || !f.Mode().IsRegular() {
			return "", util.ErrInvalidArgument
		}
		document = f
	}
	if document == nil {
		return "", util.ErrInvalidArgument
	}
	if document.UncompressedSize64 > documentXMLMaxSize {
		return "", ErrManuscriptImportTooLarge
	}
	r, err := document.Open()
	if err != nil {
		return "", util.ErrInvalidArgument
	}
	defer r.Close()
	limited := &io.LimitedReader{R: r, N: documentXMLMaxSize + 1}
	body, err := wordBody(xml.NewDecoder(limited))
	if limited.N == 0 {
		return "", ErrManuscriptImportTooLarge
	}
	return body, err
}

func wordHeading(el xml.StartElement) int {
	for _, attr := range el.Attr {
		if attr.Name.Local != "val" {
			continue
		}
		if el.Name.Local == "outlineLvl" {
			if len(attr.Value) == 1 && attr.Value[0] >= '0' && attr.Value[0] <= '5' {
				return int(attr.Value[0]-'0') + 1
			}
			break
		}
		style := strings.ToLower(strings.ReplaceAll(attr.Value, " ", ""))
		if style == "title" || style == "标题" {
			return 1
		}
		for _, prefix := range []string{"heading", "标题"} {
			if n, ok := strings.CutPrefix(style, prefix); ok {
				if level, err := strconv.Atoi(n); err == nil && level >= 1 && level <= 6 {
					return level
				}
			}
		}
	}
	return 0
}

// Read only visible text runs in the main document, without following any relationships.
func wordBody(decoder *xml.Decoder) (string, error) {
	var out, paragraph strings.Builder
	var namespace string
	var depth, bodyDepth, paragraphDepth, textDepth, heading, tables, cells int
	var firstRow, hasText bool
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", util.ErrInvalidArgument
		}
		switch el := token.(type) {
		case xml.Directive:
			return "", util.ErrInvalidArgument
		case xml.StartElement:
			depth++
			if depth > 128 {
				return "", util.ErrInvalidArgument
			}
			if depth == 1 {
				namespace = el.Name.Space
				if el.Name.Local != "document" || (namespace != "http://schemas.openxmlformats.org/wordprocessingml/2006/main" && namespace != "http://purl.oclc.org/ooxml/wordprocessingml/main") {
					return "", util.ErrInvalidArgument
				}
			}
			if el.Name.Space != namespace {
				continue
			}
			if depth == 2 && el.Name.Local == "body" {
				bodyDepth = depth
			}
			if bodyDepth == 0 {
				continue
			}
			switch el.Name.Local {
			case "tbl":
				tables++
				if tables == 1 {
					firstRow = true
				}
			case "tr":
				if tables == 1 {
					cells = 0
					out.WriteByte('|')
				}
			case "tc":
				if tables == 1 {
					cells++
					out.WriteByte(' ')
				}
			case "p":
				if paragraphDepth == 0 {
					paragraphDepth, heading = depth, 0
				}
			case "pStyle", "outlineLvl":
				if level := wordHeading(el); level != 0 {
					heading = level
				}
			case "t":
				if paragraphDepth != 0 {
					textDepth = depth
				}
			case "br", "cr":
				if paragraphDepth != 0 {
					paragraph.WriteByte('\n')
				}
			case "tab":
				if paragraphDepth != 0 {
					paragraph.WriteByte(' ')
				}
			}
		case xml.CharData:
			if textDepth == depth && depth > 0 {
				paragraph.Write(el)
			}
		case xml.EndElement:
			depth--
			if bodyDepth == 0 || el.Name.Space != namespace {
				continue
			}
			switch el.Name.Local {
			case "t":
				textDepth = 0
			case "p":
				if depth+1 != paragraphDepth {
					continue
				}
				paragraphDepth = 0
				text := strings.TrimSpace(paragraph.String())
				paragraph.Reset()
				if text == "" {
					continue
				}
				hasText = true
				if tables == 0 && heading != 0 {
					out.WriteString(strings.Repeat("#", heading) + " ")
				}
				if tables == 0 {
					out.WriteString(plainTextMarkdown(text))
					out.WriteString("\n\n")
				} else {
					out.WriteString(plainTextEscapes.Replace(strings.ReplaceAll(text, "\n", " ")))
					out.WriteByte(' ')
				}
			case "tc":
				if tables == 1 {
					out.WriteByte('|')
				}
			case "tr":
				if tables == 1 {
					out.WriteByte('\n')
					if firstRow {
						out.WriteString("|" + strings.Repeat(" --- |", cells) + "\n")
						firstRow = false
					}
				}
			case "tbl":
				tables--
				if tables == 0 {
					out.WriteByte('\n')
				}
			case "body":
				bodyDepth = 0
			}
		}
		if out.Len()+paragraph.Len() > manuscriptBodyMaxSize+2 {
			return "", ErrManuscriptImportTooLarge
		}
	}
	if namespace == "" {
		return "", util.ErrInvalidArgument
	}
	if !hasText {
		return "", ErrManuscriptImportEmpty
	}
	return strings.TrimSpace(out.String()), nil
}
