// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package references

import (
	"net/url"
	"path"
	"strconv"
	"strings"
)

// DiscussionURL identifies a local discussion route, including its issue and REST aliases.
func DiscussionURL(site, link *url.URL) (owner, repo string, index int64, local bool) {
	if site.Host == "" || !strings.EqualFold(strings.TrimSuffix(site.Hostname(), "."), strings.TrimSuffix(link.Hostname(), ".")) {
		return
	}
	port := func(u *url.URL) string {
		p := u.Port()
		if p == "80" && u.Scheme == "http" || p == "443" && u.Scheme == "https" {
			return ""
		}
		return p
	}
	if port(site) != port(link) {
		return
	}
	base := strings.TrimSuffix(site.Path, "/") + "/"
	relative, ok := strings.CutPrefix(path.Clean(link.Path), base)
	if !ok {
		return
	}
	relative = strings.TrimPrefix(relative, "api/v1/repos/")
	parts := strings.Split(relative, "/")
	if len(parts) < 3 || parts[2] != "discussions" && parts[2] != "issues" {
		return
	}
	if len(parts) >= 4 {
		index, _ = strconv.ParseInt(parts[3], 10, 64)
	}
	return parts[0], parts[1], index, true
}
