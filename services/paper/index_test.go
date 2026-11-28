// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"testing"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSyncPaperMetadata(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	gitRepo, _ := commitPaperTree(t, map[string]string{
		"paper.md": "---\ntitle: \"  Indexed Draft Paper  \"\nauthors:\n  - Ada\n  - \"  \"\n  - Alan\nabstract: Short summary.\n---\nBody\n",
	})

	repo := &repo_model.Repository{
		ID:            1,
		Name:          "repo1",
		DefaultBranch: "main",
		IsEmpty:       false,
	}

	require.NoError(t, SyncPaperMetadata(t.Context(), repo, gitRepo))

	gotMap, err := paper_model.GetPaperMetadataByRepoIDs(t.Context(), []int64{1})
	require.NoError(t, err)
	require.Contains(t, gotMap, int64(1))
	assert.Equal(t, "Indexed Draft Paper", gotMap[1].Title)
	assert.Equal(t, "indexed draft paper", gotMap[1].LowerTitle)
	assert.Equal(t, []string{"Ada", "Alan"}, gotMap[1].Authors)
	assert.Equal(t, "Short summary.", gotMap[1].Abstract)
	assert.Zero(t, gotMap[1].LatestRevisionID)

	// Empty repo clears metadata row.
	require.NoError(t, SyncPaperMetadata(t.Context(), &repo_model.Repository{ID: 1, IsEmpty: true}, gitRepo))
	gotMap, err = paper_model.GetPaperMetadataByRepoIDs(t.Context(), []int64{1})
	require.NoError(t, err)
	assert.Empty(t, gotMap)
}
