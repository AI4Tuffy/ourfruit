// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"net/url"
	"strings"
	"testing"

	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelect(t *testing.T) {
	sel, err := Select(url.Values{"paper_commit": {"abc"}})
	require.NoError(t, err)
	assert.Equal(t, "abc", sel.Commit)

	sel, err = Select(url.Values{"revision": {"42"}})
	require.NoError(t, err)
	assert.Equal(t, int64(42), sel.RevisionID)

	sel, err = Select(url.Values{"draft": {"true"}})
	require.NoError(t, err)
	assert.True(t, sel.Draft)

	for _, invalid := range []url.Values{
		{"draft": {"not-a-bool"}},
		{"revision": {"0"}},
		{"revision": {"-1"}},
		{"draft": {"true"}, "revision": {"1"}},
		{"paper_commit": {"abc"}, "draft": {"true"}},
		{"paper_commit": {"abc"}, "revision": {"1"}},
	} {
		_, err := Select(invalid)
		assert.Error(t, err)
	}
}

func TestIsMaterialPath(t *testing.T) {
	for _, valid := range []string{"data/counts.csv", "scripts/reproduce.py", "appendix.pdf"} {
		assert.True(t, IsMaterialPath(valid), valid)
	}
	for _, invalid := range []string{"", ".", "../secret", `a\b.csv`, ".hidden", "sub/.env", "README.md", "README.en.md", "paper.md", "paper.pdf", "paper.tex"} {
		assert.False(t, IsMaterialPath(invalid), invalid)
	}
}

func TestPaperRevisionHelpers(t *testing.T) {
	sha1 := strings.Repeat("a", 40)
	sha256 := strings.Repeat("b", 64)
	assert.True(t, IsPaperRevisionTag(RevisionTagPrefix+sha1))
	assert.True(t, IsPaperRevisionTag(RevisionTagPrefix+sha256))
	assert.False(t, IsPaperRevisionTag("v1"))
	assert.False(t, IsPaperRevisionTag(RevisionTagPrefix+"not-a-sha"))

	assert.True(t, IsPaperRevision(&repo_model.Release{TagName: RevisionTagPrefix + sha1}))
	assert.False(t, IsPaperRevision(&repo_model.Release{TagName: RevisionTagPrefix + sha1, IsDraft: true}))
	assert.False(t, IsPaperRevision(&repo_model.Release{TagName: RevisionTagPrefix + sha1, IsTag: true}))
	assert.False(t, IsPaperRevision(&repo_model.Release{TagName: "v1"}))
	assert.False(t, IsPaperRevision(nil))
}

func TestPassageURL(t *testing.T) {
	sha := strings.Repeat("c", 40)
	assert.Equal(t, "/u/p?paper_commit="+sha, PassageURL("/u/p", sha, ""))
	assert.Equal(t, "/u/p?paper_commit="+sha+"#sec%202", PassageURL("/u/p", sha, "sec 2"))
}
