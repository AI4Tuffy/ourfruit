// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper_test

import (
	"testing"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManuscriptSnapshots(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	rev := unittest.AssertExistsAndLoadBean(t, &paper_model.Revision{RepoID: 2, Version: 1})
	m := &paper_model.Manuscript{
		RepoID: 1, CommitID: "first", Title: "论文", Abstract: "First paragraph.\nSecond paragraph.",
		References: []paper_model.Reference{
			{DOI: "10.1000/first"},
			{Paper: "author/other", Version: "v1", Relation: "replicates", CitedRevisionID: rev.ID, WorkKey: "paper:2"},
			{Paper: "legacy", Version: "old", Relation: "unresolved"},
		},
	}

	require.NoError(t, paper_model.SaveManuscript(ctx, m))
	get := func(revisionID int64) *paper_model.Manuscript {
		t.Helper()
		got, err := paper_model.GetManuscript(ctx, m.RepoID, revisionID)
		require.NoError(t, err)
		return got
	}
	draft := get(0)
	assert.Equal(t, m.ID, draft.ID)
	assert.Equal(t, m.Title, draft.Title)
	assert.Equal(t, m.Abstract, draft.Abstract)
	require.Len(t, draft.References, 3)
	for i, ref := range draft.References {
		assert.Positive(t, ref.ID)
		assert.Equal(t, draft.ID, ref.ManuscriptID)
		assert.Equal(t, i+1, ref.Position)
	}
	assert.Equal(t, m.References[0].DOI, draft.References[0].DOI)
	assert.Equal(t, rev.ID, draft.References[1].CitedRevisionID)
	assert.Equal(t, "unresolved", draft.References[2].Relation)
	require.NoError(t, paper_model.SaveManuscript(ctx, m))
	assert.Equal(t, draft, get(0))

	published := *m
	published.RevisionID = 1
	require.NoError(t, paper_model.SaveManuscript(ctx, &published))
	assert.NotEqual(t, draft.ID, published.ID)

	m.CommitID = "second"
	m.Abstract = ""
	m.References = nil
	require.NoError(t, paper_model.SaveManuscript(ctx, m))
	assert.Empty(t, get(0).References)
	assert.Empty(t, get(0).Abstract)
	assert.Equal(t, "first", get(1).CommitID)
	require.Len(t, get(1).References, 3)

	require.NoError(t, paper_model.DeleteDraftManuscript(ctx, 1))
	_, err := paper_model.GetManuscript(ctx, 1, 0)
	require.ErrorIs(t, err, util.ErrNotExist)

	require.NoError(t, paper_model.DeleteManuscriptsByRepoID(ctx, 2))
	ref := get(1).References[1]
	assert.Zero(t, ref.CitedRevisionID)
	assert.Empty(t, ref.WorkKey)
	assert.Equal(t, "author/other", ref.Paper)
	assert.Equal(t, "v1", ref.Version)
	assert.Equal(t, "replicates", ref.Relation)
	require.NoError(t, paper_model.SaveManuscript(ctx, &published))
	assert.Zero(t, get(1).References[1].CitedRevisionID)
	published.CommitID = "different"
	require.ErrorIs(t, paper_model.SaveManuscript(ctx, &published), util.ErrAlreadyExist)

	require.NoError(t, paper_model.DeleteManuscriptsByRepoID(ctx, 1))
	_, err = paper_model.GetManuscript(ctx, 1, 1)
	require.ErrorIs(t, err, util.ErrNotExist)
	unittest.AssertNotExistsBean(t, &paper_model.Reference{ManuscriptID: published.ID})
}
