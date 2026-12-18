// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package guide

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOutline(t *testing.T) {
	for _, docs := range []*Guide{Chinese, English} {
		names, err := fs.Glob(files, path.Join(docs.dir, "*.md"))
		assert.NoError(t, err)
		assert.Len(t, docs.pages, len(names), "every embedded %s guide is listed in the outline", docs.Lang)
		for _, page := range docs.pages {
			assert.NotEmpty(t, page.Title, page.Slug)
			assert.NotContains(t, page.text, "<!--", page.Slug)
			assert.NotContains(t, page.Markdown, "](../", "%s/%s links outside the guide", docs.Lang, page.Slug)
			assert.NotContains(t, page.Markdown, "github.com/AI4Tuffy/ourfruit", "%s/%s references the private repository", docs.Lang, page.Slug)
		}
		assert.Nil(t, docs.pages[0].Previous())
		assert.Equal(t, docs.pages[1], docs.pages[0].Next())
	}
	han := regexp.MustCompile(`\p{Han}`)
	for _, page := range English.pages {
		assert.False(t, han.MatchString(page.Title+page.text), "%s has untranslated text", page.Slug)
	}
	assert.Same(t, Chinese, For("zh-TW"))
	assert.Same(t, English, For("en-US"))
	assert.Same(t, English, For("de-DE"))
}

func TestSearch(t *testing.T) {
	assert.Empty(t, Chinese.Search(" "))
	assert.Empty(t, Chinese.Search("no-such-term-anywhere"))

	matches := Chinese.Search("撤回 发布")
	assert.NotEmpty(t, matches)
	assert.Equal(t, "publishing", matches[0].Page.Slug, "pages with every term in the title come first")
	for _, match := range matches {
		assert.True(t, strings.EqualFold(match.Highlight, "撤回"), match.Page.Slug)
	}

	matches = English.Search("retracting publishing")
	assert.NotEmpty(t, matches)
	assert.Equal(t, "publishing", matches[0].Page.Slug)

	matches = Chinese.Search("PAPER.PDF")
	assert.NotEmpty(t, matches)
	assert.Equal(t, "paper.pdf", matches[0].Highlight, "terms are case-insensitive and keep the page's spelling")
}
