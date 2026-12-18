// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"testing"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadingReferences(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	require.NoError(t, paper_model.UpsertPaperMetadata(ctx, &paper_model.Metadata{RepoID: 1, LatestRevisionID: 1, Title: "Latest", Authors: []string{"Ada"}}))
	require.NoError(t, paper_model.SaveManuscript(ctx, &paper_model.Manuscript{RepoID: 1, RevisionID: 1, CommitID: "first", Title: "First"}))
	public, private, missing := int64(1), int64(11), int64(0)
	refs := []Reference{
		{DOI: "https://doi.org/10.1000/example"},
		{Paper: "former/name", CitedRevisionID: &public, Relation: "replicates"},
		{Paper: "user2/repo2", CitedRevisionID: &private},
		{Paper: "user2/repo1", CitedRevisionID: &missing},
	}
	items, err := ReadingReferences(ctx, nil, 40, &paper_model.Revision{ID: 2}, refs)
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, "10.1000/example", items[0].DOI)
	assert.Equal(t, "user2/repo1", items[1].Repo.FullName())
	assert.Equal(t, "First", items[1].Title)
	assert.Equal(t, []string{"Ada"}, items[1].Authors)
	assert.Equal(t, paper_model.PaperCitationReplicates, items[1].Relation)
	owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	preview, err := ReadingReferences(ctx, owner, 40, nil, []Reference{{Paper: "user2/repo2", Version: "v1"}, refs[0]})
	require.NoError(t, err)
	require.Len(t, preview, 2)
	assert.Equal(t, private, preview[0].RevisionID)
	assert.Equal(t, "v1", preview[0].Version)
	absent, err := ReadingReferences(ctx, owner, 40, nil, refs[3:])
	require.NoError(t, err)
	assert.Empty(t, absent)

	// A legacy reference without a version must not switch to a newer publication.
	require.NoError(t, paper_model.ReplacePaperCitations(ctx, 2, []*paper_model.Citation{
		{RepoID: 40, ReleaseID: 2, CitedRepoID: 1, CitedReleaseID: public, Relation: paper_model.PaperCitationCites},
	}))
	newer, err := paper_model.CreatePaperRevision(ctx, &paper_model.Revision{RepoID: 1, CommitID: "another", TagName: "another"})
	require.NoError(t, err)
	require.NoError(t, paper_model.UpsertPaperMetadata(ctx, &paper_model.Metadata{RepoID: 1, LatestRevisionID: newer.ID, Title: "Second", Authors: []string{"New byline"}}))
	legacy, err := ReadingReferences(ctx, nil, 40, &paper_model.Revision{ID: 2}, []Reference{{Paper: "user2/repo1"}, refs[0]})
	require.NoError(t, err)
	require.Len(t, legacy, 2)
	assert.Equal(t, public, legacy[0].RevisionID)
	assert.Equal(t, newer.Version, legacy[0].LatestVersion)
	assert.Equal(t, "First", legacy[0].Title)
	assert.Empty(t, legacy[0].Authors)
	assert.Equal(t, "10.1000/example", legacy[1].DOI)
}

func TestPassageChanges(t *testing.T) {
	before := []string{"One", "Two", "Three", "Four", "Five"}
	assert.Equal(t, map[int]string{2: "modified", 4: "deleted"}, PassageChanges(before, []string{"One", "Second", "Three", "Five"}))
	assert.Equal(t, map[int]string{1: "modified", 3: "deleted"}, PassageChanges(before[:3], []string{"First", "Two"}))
	assert.Empty(t, PassageChanges(before, []string{"Three", "One", "Two", "Four", "Five", "Extra"}))
	assert.Equal(t, map[int]string{2: "review", 3: "review"}, PassageChanges(before, []string{"One", "Combined", "Four", "Five"}))
	assert.Equal(t, map[int]string{1: "deleted"}, PassageChanges([]string{"One"}, nil))
	assert.Equal(t, map[int]string{1: "review", 3: "review"}, PassageChanges([]string{"Same", "Two", "Same"}, []string{"Same", "Two"}))
}
