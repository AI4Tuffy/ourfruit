// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper_test

import (
	"fmt"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindCitationOverlap(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	publish := func(repoID int64, version int, withdrawn bool, refs ...paper_model.Reference) int64 {
		t.Helper()
		rev := &paper_model.Revision{RepoID: repoID, Version: version, CommitID: fmt.Sprintf("revision-%d-%d", repoID, version)}
		if withdrawn {
			rev.RetractedUnix = 1
		}
		require.NoError(t, db.Insert(ctx, rev))
		require.NoError(t, paper_model.SaveManuscript(ctx, &paper_model.Manuscript{
			RepoID: repoID, RevisionID: rev.ID, CommitID: rev.CommitID, Title: fmt.Sprintf("Paper %d v%d", repoID, version), References: refs,
		}))
		return rev.ID
	}
	find := func(user *user_model.User, repoID int64, limit int) *paper_model.CitationOverlap {
		t.Helper()
		out, err := paper_model.FindCitationOverlap(ctx, user, repoID, limit)
		require.NoError(t, err)
		return out
	}
	doi := paper_model.Reference{WorkKey: "doi:10.1000/common"}
	preprint := paper_model.Reference{WorkKey: "arxiv:2401.12345"}
	first := paper_model.Reference{WorkKey: "paper:4", CitedRevisionID: publish(4, 1, false)}
	next := paper_model.Reference{WorkKey: "paper:4", CitedRevisionID: publish(4, 2, false)}
	withdrawn := paper_model.Reference{WorkKey: "paper:4", CitedRevisionID: publish(4, 3, true)}
	retractedOnly := paper_model.Reference{WorkKey: "paper:23", CitedRevisionID: publish(23, 1, true)}
	private := paper_model.Reference{WorkKey: "paper:2", CitedRevisionID: publish(2, 2, false, doi, next, preprint)}
	source := publish(1, 2, false, preprint, private, first, doi, next, doi, retractedOnly,
		paper_model.Reference{WorkKey: "paper:27"}, paper_model.Reference{}, paper_model.Reference{WorkKey: "doi:10.1000/unique"})
	publish(1, 3, true, doi)
	require.NoError(t, paper_model.SaveManuscript(ctx, &paper_model.Manuscript{
		RepoID: 1, CommitID: "draft", References: []paper_model.Reference{next},
	}))
	solo := find(nil, 1, 10)
	assert.Equal(t, 4, solo.Total)
	assert.Empty(t, solo.Matches)

	publish(33, 1, false, first)
	best := publish(33, 2, false, doi, next, preprint, doi, private, paper_model.Reference{WorkKey: "doi:10.1000/other"})
	publish(33, 3, true, preprint)
	publish(10, 1, false, preprint, next)
	publish(10, 2, false, doi, doi, withdrawn, private)
	publish(11, 1, false, preprint)
	out := find(nil, 1, 2)
	assert.Equal(t, source, out.RevisionID)
	assert.Equal(t, 2, out.Version)
	assert.Equal(t, 4, out.Total)
	assert.True(t, out.Truncated)
	require.Len(t, out.Matches, 2)
	assert.Equal(t, &paper_model.CitationMatch{
		RepoID: 33, RevisionID: best, Version: 2, Total: 4, Title: "Paper 33 v2",
		Shared: []string{preprint.WorkKey, first.WorkKey, doi.WorkKey},
	}, out.Matches[0])
	assert.Equal(t, int64(10), out.Matches[1].RepoID)
	assert.Equal(t, 1, out.Matches[1].Total)
	assert.Equal(t, []string{doi.WorkKey}, out.Matches[1].Shared)

	public := find(nil, 1, 10)
	assert.False(t, public.Truncated)
	require.Len(t, public.Matches, 3)
	assert.Equal(t, int64(11), public.Matches[2].RepoID)
	assert.Zero(t, find(nil, 2, 10).RevisionID)
	assert.Zero(t, find(nil, 23, 10).RevisionID)
	owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	authorized := find(owner, 1, 10)
	assert.Equal(t, 5, authorized.Total)
	require.Len(t, authorized.Matches, 4)
	assert.Equal(t, int64(2), authorized.Matches[1].RepoID)
	assert.Equal(t, []string{preprint.WorkKey, private.WorkKey, first.WorkKey, doi.WorkKey}, authorized.Matches[0].Shared)
}
