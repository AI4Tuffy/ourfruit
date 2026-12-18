// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paperfile

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/modules/citationid"

	"go.yaml.in/yaml/v4"
)

const (
	DetailsPath    = "paper.yaml"
	BodyPath       = "paper.md"
	ReferencesPath = "references.yaml"
)

type Details struct {
	Title      string   `yaml:"title"`
	Abstract   string   `yaml:"abstract"`
	Keywords   []string `yaml:"keywords,omitempty"`
	Language   string   `yaml:"language,omitempty"`
	BodyFormat string   `yaml:"body_format,omitempty"`
}

type Reference struct {
	CiteKey         string `yaml:"cite_key,omitempty" json:"cite_key,omitempty"`
	CitedRevisionID *int64 `yaml:"-" json:"-"`
	Paper           string `yaml:"paper,omitempty" json:"paper,omitempty"`
	Version         string `yaml:"version,omitempty" json:"version,omitempty"`
	Relation        string `yaml:"relation,omitempty" json:"relation,omitempty"`
	ArXiv           string `yaml:"arxiv,omitempty" json:"arxiv,omitempty"`
	DOI             string `yaml:"doi,omitempty" json:"doi,omitempty"`
}

var paperVersion = regexp.MustCompile(`^[vV]?[1-9][0-9]*$`)

var CitationKey = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,63}$`)

func Parse(details, references []byte) (Details, []Reference, error) {
	var d Details
	var refs []Reference
	if err := yaml.Load(details, &d, yaml.WithKnownFields()); err != nil || strings.TrimSpace(d.Title) == "" || utf8.RuneCountInString(d.Title) > 255 || strings.ContainsAny(d.Title, "\r\n") || (d.BodyFormat != "" && d.BodyFormat != "markdown" && d.BodyFormat != "latex") {
		return d, nil, errors.New("Invalid paper.yaml / 论文信息格式错误")
	}
	if d.BodyFormat == "markdown" {
		d.BodyFormat = ""
	}
	if err := yaml.Load(references, &refs, yaml.WithKnownFields()); err != nil || refs == nil {
		return d, nil, errors.New("Expected a list in references.yaml / 参考文献文件应为列表，无引用时填写 []")
	}
	keys := map[string]bool{}
	for i := range refs {
		r := &refs[i]
		targets := 0
		for _, s := range []string{r.Paper, r.ArXiv, r.DOI} {
			if strings.TrimSpace(s) != "" {
				targets++
			}
		}
		if targets != 1 || (r.CiteKey != "" && (!CitationKey.MatchString(r.CiteKey) || keys[r.CiteKey])) {
			return d, nil, errors.New("Invalid reference or duplicate key in references.yaml / 参考文献格式错误或标识重复")
		}
		switch {
		case r.DOI != "":
			if r.DOI = citationid.NormalizeDOI(r.DOI); r.DOI == "" {
				return d, nil, errors.New("Invalid DOI in references.yaml / 参考文献 DOI 格式错误")
			}
		case r.ArXiv != "":
			if r.ArXiv = citationid.NormalizeArXiv(r.ArXiv); r.ArXiv == "" {
				return d, nil, errors.New("Invalid arXiv ID in references.yaml / 参考文献 arXiv 编号格式错误")
			}
		default:
			owner, name, _ := strings.Cut(r.Paper, "/")
			if owner == "" || name == "" || strings.ContainsAny(name, "/?#") || r.Version != "" && !paperVersion.MatchString(r.Version) {
				return d, nil, errors.New("Use owner/repo and an optional version such as v1 / 请填写 所有者/论文名，版本号可选，如 v1")
			}
		}
		keys[r.CiteKey] = true
	}
	return d, refs, nil
}
