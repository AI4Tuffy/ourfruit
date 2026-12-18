// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package guide

import (
	"embed"
	"path"
	"regexp"
	"strings"
)

//go:embed *.md en/*.md
var files embed.FS

// Guide is one language edition of the user docs, every edition has the same pages
type Guide struct {
	Lang       string
	Categories []*Category
	dir        string
	pages      []*Page
}

type Category struct {
	Key   string // the title is the locale string "docs.category.<key>"
	Icon  string
	Pages []*Page
}

type Page struct {
	Slug     string
	Title    string
	Category *Category
	Markdown string // without the title line
	guide    *Guide
	text     string
	index    int
}

type outlineCategory struct {
	key, icon string
	slugs     []string
}

var outline = []outlineCategory{
	{"getting_started", "octicon-rocket", []string{"getting-started", "explore", "faq"}},
	{"account", "octicon-person", []string{"account", "settings"}},
	{"reading", "octicon-book", []string{"reading", "materials", "citations", "reading-list"}},
	{"discussions", "octicon-comment-discussion", []string{"discussions", "verifications"}},
	{"writing", "octicon-pencil", []string{"new-paper", "editing", "proposals", "publishing", "paper-pdf"}},
	{"teams", "octicon-people", []string{"permissions", "organizations", "repo-settings"}},
	{"cli", "octicon-terminal", []string{"paper-cli"}},
	{"administration", "octicon-server", []string{"admin", "deployment", "linux"}},
}

var (
	Chinese = load("zh-CN", ".")
	English = load("en-US", "en")
)

// For returns the edition for a UI language, Chinese for every Chinese locale and English for the rest
func For(lang string) *Guide {
	if strings.HasPrefix(lang, "zh") {
		return Chinese
	}
	return English
}

func load(lang, dir string) *Guide {
	guide := &Guide{Lang: lang, dir: dir}
	for _, item := range outline {
		category := &Category{Key: item.key, Icon: item.icon}
		for _, slug := range item.slugs {
			content, err := files.ReadFile(path.Join(dir, slug+".md"))
			if err != nil {
				panic(err) // TestOutline keeps the outline and the embedded files in sync
			}
			title, body, _ := strings.Cut(string(content), "\n")
			page := &Page{Slug: slug, Title: strings.TrimPrefix(title, "# "), Category: category, Markdown: body, guide: guide, text: plainText(body), index: len(guide.pages)}
			category.Pages = append(category.Pages, page)
			guide.pages = append(guide.pages, page)
		}
		guide.Categories = append(guide.Categories, category)
	}
	return guide
}

func (g *Guide) Lookup(slug string) *Page {
	for _, page := range g.pages {
		if page.Slug == slug {
			return page
		}
	}
	return nil
}

func (p *Page) Previous() *Page {
	if p.index == 0 {
		return nil
	}
	return p.guide.pages[p.index-1]
}

func (p *Page) Next() *Page {
	if p.index == len(p.guide.pages)-1 {
		return nil
	}
	return p.guide.pages[p.index+1]
}

var (
	markdownLink   = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	markdownSyntax = regexp.MustCompile("(?m)<!--.*?-->|^\\s*(?:[-+]|\\d+\\.)\\s|```\\w*|[#*`|>]+|-{3,}")
)

func plainText(markdown string) string {
	text := markdownLink.ReplaceAllString(markdown, "$1")
	return strings.Join(strings.Fields(markdownSyntax.ReplaceAllString(text, " ")), " ")
}

// Match is a search hit, Highlight is the first occurrence of the first search term in the page text
type Match struct {
	Page                     *Page
	Before, Highlight, After string
}

const (
	snippetBefore = 24
	snippetAfter  = 80
)

// Search returns the pages containing all terms of the query, those with every term in the title first
func (g *Guide) Search(query string) []*Match {
	var terms []*regexp.Regexp
	for term := range strings.FieldsSeq(query) {
		terms = append(terms, regexp.MustCompile("(?i)"+regexp.QuoteMeta(term)))
	}
	if len(terms) == 0 {
		return nil
	}
	var inTitle, inText []*Match
	for _, page := range g.pages {
		titleHasAll, hasAll := true, true
		for _, term := range terms {
			inPageTitle := term.MatchString(page.Title)
			titleHasAll = titleHasAll && inPageTitle
			hasAll = hasAll && (inPageTitle || term.MatchString(page.text))
		}
		if !hasAll {
			continue
		}
		match := &Match{Page: page}
		if loc := terms[0].FindStringIndex(page.text); loc != nil {
			match.Before, match.Highlight, match.After = page.text[:loc[0]], page.text[loc[0]:loc[1]], page.text[loc[1]:]
		} else {
			match.After = page.text
		}
		if before := []rune(match.Before); len(before) > snippetBefore {
			match.Before = "…" + string(before[len(before)-snippetBefore:])
		}
		if after := []rune(match.After); len(after) > snippetAfter {
			match.After = string(after[:snippetAfter]) + "…"
		}
		if titleHasAll {
			inTitle = append(inTitle, match)
		} else {
			inText = append(inText, match)
		}
	}
	return append(inTitle, inText...)
}
