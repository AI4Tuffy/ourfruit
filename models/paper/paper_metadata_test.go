// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaperMetadataCRUD(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	meta := &paper_model.Metadata{
		RepoID:              1,
		Title:               "Sample Title",
		LowerTitle:          "sample title",
		Authors:             []string{"Ada Lovelace", "Grace Hopper"},
		LowerAuthors:        "ada lovelace\ngrace hopper",
		Abstract:            "Empirical benchmarks.",
		LatestRevisionID:    12,
		LatestPublishedUnix: 1700000000,
	}
	require.NoError(t, paper_model.UpsertPaperMetadata(t.Context(), meta))

	gotMap, err := paper_model.GetPaperMetadataByRepoIDs(t.Context(), []int64{1, 99999})
	require.NoError(t, err)
	require.Contains(t, gotMap, int64(1))
	assert.Equal(t, "Sample Title", gotMap[1].Title)
	assert.Equal(t, []string{"Ada Lovelace", "Grace Hopper"}, gotMap[1].Authors)
	assert.Equal(t, int64(12), gotMap[1].LatestRevisionID)

	// Update existing record to draft.
	require.NoError(t, paper_model.UpsertPaperMetadata(t.Context(), &paper_model.Metadata{
		RepoID:              1,
		Title:               "Updated Draft",
		LowerTitle:          "updated draft",
		Authors:             []string{},
		LowerAuthors:        "",
		Abstract:            "Draft abstract.",
		LatestRevisionID:    0,
		LatestPublishedUnix: 0,
	}))
	gotMap, err = paper_model.GetPaperMetadataByRepoIDs(t.Context(), []int64{1})
	require.NoError(t, err)
	assert.Equal(t, "Updated Draft", gotMap[1].Title)
	assert.Zero(t, gotMap[1].LatestRevisionID)

	// Test search filters & ordering against repository table.
	repos, count, err := repo_model.SearchRepository(t.Context(), repo_model.SearchRepoOptions{
		ListOptions:          db.ListOptions{Page: 1, PageSize: 10},
		Keyword:              "draft abstract",
		IncludePaperMetadata: true,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	require.Len(t, repos, 1)
	assert.Equal(t, int64(1), repos[0].ID)

	_, pubCount, err := repo_model.SearchRepository(t.Context(), repo_model.SearchRepoOptions{
		ListOptions:   db.ListOptions{Page: 1, PageSize: 10},
		Keyword:       "draft abstract",
		PublishedOnly: true,
	})
	require.NoError(t, err)
	assert.Zero(t, pubCount)

	require.NoError(t, paper_model.DeletePaperMetadataByRepoID(t.Context(), 1))
	gotMap, err = paper_model.GetPaperMetadataByRepoIDs(t.Context(), []int64{1})
	require.NoError(t, err)
	assert.Empty(t, gotMap)
}
