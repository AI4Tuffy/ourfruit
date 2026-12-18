// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

// Package citationid normalizes identifiers without contacting their resolvers.
package citationid

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keep composite index entries within PostgreSQL's B-tree size limit.
const maxIDBytes = 2 * 1024

var (
	doiPattern   = regexp.MustCompile(`^10\.[0-9]{4,9}/[^\s\pZ\pC<>"#?]+$`)
	arxivPattern = regexp.MustCompile(`^([0-9]{2}(?:0[1-9]|1[0-2]))\.([0-9]{4,5})(v[1-9][0-9]*)?$`)
)

func resolverPath(value string, hosts ...string) string {
	if !strings.Contains(value, "://") {
		value = "https://" + strings.TrimPrefix(value, "//")
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || !slices.Contains(hosts, strings.ToLower(u.Host)) {
		return ""
	}
	return strings.TrimPrefix(u.Path, "/")
}

// NormalizeDOI preserves the spelling supplied by the author. Only resolver URLs are unescaped.
func NormalizeDOI(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 4 && strings.EqualFold(value[:4], "doi:") {
		value = strings.TrimSpace(value[4:])
	}
	if value != "" && !strings.HasPrefix(value, "10.") {
		value = resolverPath(value, "doi.org", "dx.doi.org")
	}
	if len(value) > maxIDBytes || !utf8.ValidString(value) || !doiPattern.MatchString(value) || len(strings.ToLower(value)) > maxIDBytes {
		return ""
	}
	return value
}

// NormalizeArXiv accepts identifiers issued since April 2007 and keeps explicit versions.
func NormalizeArXiv(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimSpace(strings.TrimPrefix(value, "arxiv:"))
	if strings.Contains(value, "/") {
		path := strings.ToLower(resolverPath(value, "arxiv.org", "www.arxiv.org"))
		kind, id, _ := strings.Cut(strings.TrimSuffix(path, "/"), "/")
		switch kind {
		case "abs":
			value = id
		case "pdf":
			value = strings.TrimSuffix(id, ".pdf")
		default:
			return ""
		}
	}
	if !validArXiv(value) {
		return ""
	}
	return value
}

func validArXiv(value string) bool {
	if len(value) > maxIDBytes {
		return false
	}
	parts := arxivPattern.FindStringSubmatch(value)
	if parts == nil || parts[1] < "0704" || strings.TrimLeft(parts[2], "0") == "" {
		return false
	}
	// https://info.arxiv.org/help/arxiv_identifier.html
	if parts[1] < "1501" {
		return len(parts[2]) == 4
	}
	return len(parts[2]) == 5
}

// ExternalIdentity separates an external work from its explicitly cited edition.
func ExternalIdentity(doi, arxiv string) (key, version string) {
	id := NormalizeArXiv(arxiv)
	doi = strings.ToLower(NormalizeDOI(doi))
	if doi != "" {
		suffix, ok := strings.CutPrefix(doi, "10.48550/arxiv.")
		if !ok || !validArXiv(suffix) {
			return "doi:" + doi, ""
		}
		// An unversioned DOI should preserve an explicit version of the same preprint.
		base, _, _ := strings.Cut(id, "v")
		if base != suffix {
			id = suffix
		}
	}
	if id == "" {
		return "", ""
	}
	base, _, _ := strings.Cut(id, "v")
	return "arxiv:" + base, id[len(base):]
}

// ExternalKey identifies the work independently of its cited version.
func ExternalKey(doi, arxiv string) string {
	key, _ := ExternalIdentity(doi, arxiv)
	return key
}

func PaperKey(repoID int64) string {
	if repoID <= 0 {
		return ""
	}
	return "paper:" + strconv.FormatInt(repoID, 10)
}
