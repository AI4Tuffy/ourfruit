// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package citationid

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeDOI(t *testing.T) {
	for input, want := range map[string]string{
		"  10.1234/Ab.C+1  ":                                      "10.1234/Ab.C+1",
		"DOI: 10.123456789/(a);B:42":                              "10.123456789/(a);B:42",
		"10.1234/%3A":                                             "10.1234/%3A",
		"doi.org/10.1234/a%252Fb":                                 "10.1234/a%2Fb",
		"HtTp://DX.DOI.ORG/10.1234/A+B?foo=1#title":               "10.1234/A+B",
		"https://doi.org/10.1234%2FAb%28C%29%2F%E6%96%87#section": "10.1234/Ab(C)/文",
	} {
		assert.Equal(t, want, NormalizeDOI(input), input)
	}
	for _, input := range []string{
		"", "10.123/name", "10.1234567890/name", "11.1234/name", "10.1234/", "10.1234/a b",
		"10.1234/a?query", "10.1234/a#name", "10.1234/a\u200bb", "10.1234/a\xff",
		"ftp://doi.org/10.1234/x", "https://doi.org.evil.test/10.1234/x", "https://example.org@doi.org/10.1234/x",
		"https://doi.org/10.1234/%", "https://doi.org/10.1234/%20x", "https://doi.org/10.1234/x%00y",
		"https://doi.org/10.1234/%3Ctag%3E",
	} {
		assert.Empty(t, NormalizeDOI(input), input)
	}
	limit := "10.1234/" + strings.Repeat("x", maxIDBytes-8)
	assert.Equal(t, limit, NormalizeDOI(limit))
	assert.Empty(t, ExternalKey(limit+"a", ""))
	assert.Empty(t, NormalizeDOI("10.1234/"+strings.Repeat("稿", 700)))
}

func TestNormalizeArXiv(t *testing.T) {
	assert.Equal(t, "1501.00001v12", NormalizeArXiv(" ARXIV: 1501.00001V12 "))
	for input, want := range map[string]string{
		"0704.0001":                  "0704.0001",
		"arXiv:1412.9999v3":          "1412.9999v3",
		"arxiv.org/abs/2301.12345v2": "2301.12345v2",
		"https://arxiv.org/abs/2301.12345/?view=all#abstract": "2301.12345",
		"http://www.arxiv.org/pdf/2301.12345v2.pdf#page=3":    "2301.12345v2",
		"https://arxiv.org/pdf/2301.12345?download=1":         "2301.12345",
	} {
		assert.Equal(t, want, NormalizeArXiv(input), input)
	}
	for _, input := range []string{
		"", "0703.1234", "0704.0000", "1412.00001", "1501.0001", "2300.12345", "2313.12345",
		"2301.00000", "2301.123456", "2301.12345v", "2301.12345v0", "2301.12345v01", "2301x12345",
		"2301.12345v" + strings.Repeat("1", maxIDBytes),
		"2301.12345.pdf", "2301.12345#foo", "arXiv:hep-th/0301234", "https://arxiv.org/html/2301.12345",
		"https://arxiv.org/abs/2301.12345.pdf", "https://arxiv.org/pdf/2301.12345/more",
		"https://arxiv.org.evil.test/abs/2301.12345", "https://x@arxiv.org/abs/2301.12345",
	} {
		assert.Empty(t, NormalizeArXiv(input), input)
	}
}

func TestCitationKeys(t *testing.T) {
	for _, tc := range []struct {
		doi, arxiv, key, version string
	}{
		{"", "", "", ""},
		{"invalid", "2301.123", "", ""},
		{"DOI:10.1000/ArticleV2", "", "doi:10.1000/articlev2", ""},
		{"https://doi.org/10.1000/Art%2Ficle#title", "", "doi:10.1000/art/icle", ""},
		{"", "arXiv:2301.12345", "arxiv:2301.12345", ""},
		{"", "https://arxiv.org/pdf/2301.12345v2.pdf", "arxiv:2301.12345", "v2"},
		{"10.48550/arXiv.2301.12345", "", "arxiv:2301.12345", ""},
		{"https://doi.org/10.48550/ARXIV.2301.12345V12", "", "arxiv:2301.12345", "v12"},
		{"10.48550/arXiv.2301.12345", "2301.12345v2", "arxiv:2301.12345", "v2"},
		{"10.48550/arXiv.2301.12345", "2301.12346v2", "arxiv:2301.12345", ""},
		{"10.1000/arXiv.2301.12345", "", "doi:10.1000/arxiv.2301.12345", ""},
	} {
		assert.Equal(t, tc.key, ExternalKey(tc.doi, tc.arxiv), tc)
		_, version := ExternalIdentity(tc.doi, tc.arxiv)
		assert.Equal(t, tc.version, version, tc)
	}
	assert.Equal(t, "paper:42", PaperKey(42))
	assert.Empty(t, PaperKey(0))
	assert.Empty(t, PaperKey(-1))
}
