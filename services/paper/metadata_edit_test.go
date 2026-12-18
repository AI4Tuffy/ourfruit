// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEditManuscriptMetadata(t *testing.T) {
	const body = "\n## 正文\n\nFirst line  \n\n---\nLast line"
	const original = "---\ntitle: Study # note\nauthors: [甲, 乙]\nkeywords: [a, b]\nreferences:\n  - paper: owner/paper\n    version: v2\n    note: keep\n---\n" + body
	meta, text, err := SplitManuscriptForEdit(original)
	require.NoError(t, err)
	assert.Equal(t, body, text)
	assert.Equal(t, "Study", meta.Title)
	require.Equal(t, []Reference{{Paper: "owner/paper", Version: "v2"}}, meta.References)
	unchanged, err := UpdateManuscriptMetadata(original, meta)
	require.NoError(t, err)
	assert.Equal(t, original, unchanged)

	meta.Title = "完成率: 90% #1"
	meta.Abstract = "数据与方法\n---\n结果"
	meta.Authors = nil
	meta.References[0].Relation = "replicates"
	meta.References[0].CiteKey = "primary"
	meta.References = append([]Reference{{DOI: "10.1000/example"}}, meta.References...)
	edited, err := UpdateManuscriptMetadata(original, meta)
	require.NoError(t, err)
	assert.Contains(t, edited, "# note")
	assert.Contains(t, edited, "keywords: [a, b]")
	assert.Contains(t, edited, "note: keep")
	got, text, err := SplitManuscriptForEdit(edited)
	require.NoError(t, err)
	meta.Authors = []string{"甲", "乙"}
	assert.Equal(t, meta, got)
	assert.Equal(t, body, text)

	meta.Abstract, meta.References = "", nil
	cleared, err := UpdateManuscriptMetadata(edited, meta)
	require.NoError(t, err)
	assert.NotContains(t, cleared, "references:")
	assert.NotContains(t, cleared, "abstract:")
	assert.True(t, strings.HasSuffix(cleared, body))

	crlf := "\ufeff" + strings.ReplaceAll(original, "\n", "\r\n")
	_, text, err = SplitManuscriptForEdit(crlf)
	require.NoError(t, err)
	assert.Equal(t, strings.ReplaceAll(body, "\n", "\r\n"), text)
}

func TestEditManuscriptWithoutMetadata(t *testing.T) {
	const raw = "# Old document\n\nText.\n"
	meta, body, err := SplitManuscriptForEdit(raw)
	require.NoError(t, err)
	assert.Empty(t, meta)
	assert.Equal(t, raw, body)
	edited, err := UpdateManuscriptMetadata(raw, Metadata{Title: "New title"})
	require.NoError(t, err)
	assert.Equal(t, "---\ntitle: New title\n---\n"+raw, edited)
	for _, invalid := range []string{"---\ntitle: [\n---\nbody", "---\ntitle: unclosed", "---\n- item\n---\n", "---\nreferences: text\n---\n", "---\nreferences: [null]\n---\n"} {
		_, body, err := SplitManuscriptForEdit(invalid)
		require.Error(t, err)
		assert.Equal(t, invalid, body)
		_, err = UpdateManuscriptMetadata(invalid, Metadata{Title: "New"})
		require.Error(t, err)
	}
}
