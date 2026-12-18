// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package context

import (
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/templates"
)

// docsTopics maps template directories to the docs page explaining them, the longest matching prefix wins
var docsTopics = map[string]string{
	"home":                "getting-started",
	"explore":             "explore",
	"admin":               "admin",
	"status":              "faq",
	"user/auth":           "account",
	"user/profile":        "explore",
	"user/dashboard":      "reading-list",
	"user/notification":   "reading-list",
	"user/settings":       "settings",
	"org":                 "organizations",
	"paper/bookmarks":     "reading-list",
	"paper/read":          "reading",
	"paper/materials":     "materials",
	"paper/discussions":   "discussions",
	"paper/verifications": "verifications",
	"paper/citations":     "citations",
	"paper/revisions":     "publishing",
	"paper/pull_preview":  "proposals",
	"paper/feed_retired":  "explore",
	"repo":                "editing",
	"repo/create":         "new-paper",
	"repo/empty":          "new-paper",
	"repo/issue":          "discussions",
	"repo/pulls":          "proposals",
	"repo/diff/compare":   "proposals",
	"repo/watchers":       "reading-list",
	"repo/settings":       "repo-settings",
}

func (ctx *Context) docsTopic(name templates.TplName) string {
	if ctx.Data["PageIsPullList"] == true {
		return docsTopics["repo/pulls"]
	}
	if name == "paper/read" && (ctx.Data["PaperMissing"] == true || ctx.Data["PaperEmptyDraft"] == true) {
		return docsTopics["repo/create"]
	}
	for page := string(name); ; {
		if topic := docsTopics[page]; topic != "" {
			return topic
		}
		i := strings.LastIndexByte(page, '/')
		if i < 0 {
			return ""
		}
		page = page[:i]
	}
}
