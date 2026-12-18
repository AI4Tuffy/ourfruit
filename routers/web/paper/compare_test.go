// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"html/template"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaperComparison(t *testing.T) {
	comparison := paperComparison{
		Before: `<article class="paper-manuscript"><p id="result">气温<strong>升高</strong>，见<a href="/study">研究</a>。</p>
			<table><tr><td>街道</td><td>41.2</td><td>1.9</td></tr></table><p>结论</p></article>`,
		After: `<article class="paper-manuscript"><p id="result">气温<strong>下降</strong>，见<a href="/study">研究</a>。</p>
			<table><tr><td>街道</td><td>41.7</td><td>1.9</td></tr></table><p>结论</p>
			<h2>修订说明</h2><p>新增 &lt;5% 的数据。</p></article>`,
	}
	require.NoError(t, comparison.highlight("aaa", "bbb"))
	assert.Equal(t, 3, comparison.Count)
	assert.True(t, comparison.Added && comparison.Removed)
	parse := func(content template.HTML) *goquery.Document {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(content)))
		require.NoError(t, err)
		return doc
	}
	before, after := parse(comparison.Before), parse(comparison.After)
	assert.Equal(t, "升高", before.Find(`#result strong mark[data-paper-change="1"]`).Text())
	assert.Equal(t, "下降", after.Find(`#result strong mark[data-paper-change="1"]`).Text())
	assert.Equal(t, "研究", after.Find(`#result a[href="/study"]`).Text())
	assert.Equal(t, "2", before.Find(`td mark[data-paper-change="2"]`).Text())
	assert.Equal(t, "7", after.Find(`td mark[data-paper-change="2"]`).Text())
	assert.Equal(t, []string{"修订说明", "新增 <5% 的数据。"}, after.Find(`[data-paper-change="3"]`).Map(func(_ int, el *goquery.Selection) string {
		return el.Text()
	}))
	assert.Equal(t, 2, before.Find("[data-paper-change]").Length())
	assert.Equal(t, 4, after.Find("[data-paper-change]").Length())
}

func TestPaperComparisonUnchanged(t *testing.T) {
	comparison := paperComparison{
		Before: `<header>First publication</header><article class="paper-manuscript"><p><a href="/src/commit/aaa/data.csv">Data</a></p></article>`,
		After:  `<header>Correction</header><article class="paper-manuscript"><p><a href="/src/commit/bbb/data.csv">Data</a></p></article>`,
	}
	require.NoError(t, comparison.highlight("aaa", "bbb"))
	assert.True(t, comparison.Comparable)
	assert.Zero(t, comparison.Count)
}
