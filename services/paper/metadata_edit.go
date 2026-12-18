// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"bytes"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"

	"go.yaml.in/yaml/v4"
)

// Some legacy manuscripts began with an unquoted title containing a colon and space.
func ExtractManuscriptMetadata(raw []byte, out any) ([]byte, error) {
	body, err := markdown.ExtractMetadataBytes(raw, out)
	if err == nil || !startsWithYAMLFrontmatter(raw) {
		return body, err
	}
	first, rest, _ := bytes.Cut(raw, []byte{'\n'})
	line, rest, _ := bytes.Cut(rest, []byte{'\n'})
	title, ok := bytes.CutPrefix(line, []byte("title: "))
	title = bytes.TrimSpace(title)
	initial, _ := utf8.DecodeRune(title)
	if !ok || !(unicode.IsLetter(initial) || unicode.IsDigit(initial)) || !bytes.Contains(title, []byte(": ")) || bytes.Contains(title, []byte(" #")) {
		return body, err
	}
	header := append(bytes.Clone(first), "\ntitle: "...)
	header = strconv.AppendQuote(header, string(title))
	header = append(header, '\n')
	recovered, retryErr := markdown.ExtractMetadataBytes(append(header, rest...), out)
	if retryErr != nil {
		return body, err
	}
	return recovered, nil
}

func parseEditableManuscript(raw string, fields *yaml.Node) (Metadata, string, error) {
	if !startsWithYAMLFrontmatter([]byte(raw)) {
		fields.Kind = yaml.MappingNode
		return Metadata{}, raw, nil
	}
	var doc yaml.Node
	body, err := ExtractManuscriptMetadata([]byte(raw), &doc)
	if err != nil {
		return Metadata{}, raw, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return Metadata{}, raw, errors.New("expected a paper metadata mapping")
	}
	*fields = *doc.Content[0]
	var meta Metadata
	if err := fields.Decode(&meta); err != nil {
		return Metadata{}, raw, err
	}
	for i := 0; i < len(fields.Content); i += 2 {
		if fields.Content[i].Value != "references" {
			continue
		}
		entries := fields.Content[i+1].Content
		if len(entries) != len(meta.References) || slices.ContainsFunc(entries, func(n *yaml.Node) bool { return n.Kind != yaml.MappingNode }) {
			return Metadata{}, raw, errors.New("expected a list of paper references")
		}
	}
	return meta, string(body), nil
}

// SplitManuscriptForEdit separates editable fields from the unmodified manuscript body.
func SplitManuscriptForEdit(raw string) (Metadata, string, error) {
	return parseEditableManuscript(raw, &yaml.Node{})
}

func setManuscriptField(fields *yaml.Node, name string, value *yaml.Node) {
	for i := 0; i < len(fields.Content); i += 2 {
		if fields.Content[i].Value != name {
			continue
		}
		if value == nil {
			fields.Content = slices.Delete(fields.Content, i, i+2)
		} else {
			current := fields.Content[i+1]
			current.Kind, current.Style, current.Tag = value.Kind, value.Style, value.Tag
			current.Value, current.Content = value.Value, value.Content
		}
		return
	}
	if value != nil {
		fields.Content = append(fields.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: name}, value)
	}
}

func manuscriptText(value string) *yaml.Node {
	if value == "" {
		return nil
	}
	var n yaml.Node
	n.SetString(value)
	// The Markdown reader treats even an indented line of dashes as the end of the header.
	if strings.Contains(value, "\n") && strings.Contains(value, "---") {
		n.Style = yaml.DoubleQuotedStyle
	}
	return &n
}

func updateManuscriptReferences(fields *yaml.Node, previous, next []Reference) {
	if len(next) == 0 {
		setManuscriptField(fields, "references", nil)
		return
	}
	byTarget := make(map[Reference]*yaml.Node, len(previous))
	for i := 0; i < len(fields.Content); i += 2 {
		if fields.Content[i].Value == "references" {
			for j, entry := range fields.Content[i+1].Content {
				ref := previous[j]
				ref.Relation, ref.CiteKey, ref.CitedRevisionID = "", "", nil
				byTarget[ref] = entry
			}
		}
	}
	list := &yaml.Node{Kind: yaml.SequenceNode}
	for _, ref := range next {
		target := ref
		target.Relation, target.CiteKey, target.CitedRevisionID = "", "", nil
		entry := byTarget[target]
		if entry == nil {
			entry = &yaml.Node{Kind: yaml.MappingNode}
			setManuscriptField(entry, "paper", manuscriptText(ref.Paper))
			setManuscriptField(entry, "version", manuscriptText(ref.Version))
			setManuscriptField(entry, "doi", manuscriptText(ref.DOI))
			setManuscriptField(entry, "arxiv", manuscriptText(ref.ArXiv))
		}
		setManuscriptField(entry, "cite_key", manuscriptText(ref.CiteKey))
		setManuscriptField(entry, "relation", manuscriptText(ref.Relation))
		list.Content = append(list.Content, entry)
	}
	setManuscriptField(fields, "references", list)
}

// A nil author list preserves the byline. Account links are managed separately.
func UpdateManuscriptMetadata(raw string, meta Metadata) (string, error) {
	var fields yaml.Node
	old, body, err := parseEditableManuscript(raw, &fields)
	if err != nil {
		return "", err
	}
	editByline := meta.Authors != nil && !slices.Equal(old.Authors, meta.Authors)
	editDetails := old.Language != meta.Language || !slices.Equal(old.Keywords, meta.Keywords)
	if raw != "" && meta.Keywords == nil && meta.Language == "" {
		editDetails = false
	}
	if !editDetails && !editByline && old.Title == meta.Title && old.Abstract == meta.Abstract && old.BodyFormat == meta.BodyFormat && slices.Equal(old.References, meta.References) {
		return raw, nil
	}
	if editDetails {
		setManuscriptField(&fields, "language", manuscriptText(meta.Language))
		if len(meta.Keywords) > 0 {
			words := &yaml.Node{}
			if err := words.Encode(meta.Keywords); err != nil {
				return "", err
			}
			setManuscriptField(&fields, "keywords", words)
		}
	}
	if old.Title != meta.Title {
		setManuscriptField(&fields, "title", manuscriptText(meta.Title))
	}
	if editByline {
		var byline *yaml.Node
		if len(meta.Authors) > 0 {
			byline = &yaml.Node{}
			if err := byline.Encode(meta.Authors); err != nil {
				return "", err
			}
		}
		setManuscriptField(&fields, "authors", byline)
	}
	if old.Abstract != meta.Abstract {
		setManuscriptField(&fields, "abstract", manuscriptText(meta.Abstract))
	}
	if old.BodyFormat != meta.BodyFormat {
		setManuscriptField(&fields, "body_format", manuscriptText(meta.BodyFormat))
	}
	if !slices.Equal(old.References, meta.References) {
		updateManuscriptReferences(&fields, old.References, meta.References)
	}
	front, err := yaml.Marshal(&fields)
	if err != nil {
		return "", err
	}
	return "---\n" + string(front) + "---\n" + body, nil
}
