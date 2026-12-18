// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportAuthorshipAndVisibility(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	rev, err := paper_model.GetPaperRevisionByID(ctx, 1)
	require.NoError(t, err)
	const reader = 15
	report := &paper_model.Verification{RepoID: rev.RepoID, RevisionID: rev.ID, UserID: reader, Kind: "attestation", Verdict: "reproduced", DiscussionID: 1}
	endorsement := &paper_model.Verification{RepoID: rev.RepoID, RevisionID: rev.ID, UserID: reader, Kind: "endorsement", Verdict: "endorsed"}
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	require.NoError(t, paper_model.SaveVerification(ctx, endorsement))
	made, n, err := paper_model.FindUserVerifications(ctx, nil, reader, db.ListOptions{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)
	assert.Len(t, made, 2)
	_, err = db.GetEngine(ctx).ID(rev.RepoID).Cols("is_private").Update(&repo_model.Repository{IsPrivate: true})
	require.NoError(t, err)
	_, n, err = paper_model.FindUserVerifications(ctx, nil, reader, db.ListOptions{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Zero(t, n, "records on private papers stay private")
	totals := func(canRead bool, reproduced, affiliated, endorsements, affiliatedEndorsements int64) {
		t.Helper()
		s, err := paper_model.VerificationCounts(ctx, rev, canRead)
		require.NoError(t, err)
		assert.Equal(t, reproduced, s.Reproduced)
		assert.Equal(t, affiliated, s.Affiliated.Reproduced)
		assert.Equal(t, endorsements, s.Endorsements)
		assert.Equal(t, affiliatedEndorsements, s.AffiliatedEndorsements)
		assert.Equal(t, canRead, s.OpenChallenges != nil)
	}
	totals(false, 0, 0, 1, 0)
	require.NoError(t, paper_model.ConfirmAuthorship(ctx, rev, rev.PublisherID, reader, "A. Reader"))
	totals(true, 1, 0, 1, 0)
	require.NoError(t, paper_model.ConfirmAuthorship(ctx, rev, reader, reader, "A. Reader"))
	totals(true, 1, 1, 0, 1)
	require.ErrorIs(t, paper_model.SaveVerification(ctx, endorsement), util.ErrPermissionDenied)
	report.EvidenceURL = "https://example.org/run"
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	totals(false, 1, 1, 0, 1)
	rows, n, err := paper_model.ListVerifications(ctx, paper_model.VerificationOptions{RevisionID: rev.ID, Kind: "attestation"})
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Len(t, rows, 1)
	assert.Zero(t, rows[0].DiscussionID)
	assert.Equal(t, "coauthor", rows[0].Relation)
	require.NoError(t, paper_model.RemoveAuthorship(ctx, rev, reader, reader))
	totals(true, 1, 1, 0, 1)
	require.NoError(t, paper_model.RemoveAuthorship(ctx, rev, rev.PublisherID, reader))
	totals(true, 1, 0, 1, 0)
	report.DeclaredCoauthor = true
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	totals(true, 1, 1, 0, 1)
}

func TestReportCollaboratorAfterTeamDeparture(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	rev, err := paper_model.GetPaperRevisionByID(ctx, 1)
	require.NoError(t, err)
	const reader = 15
	report := &paper_model.Verification{RepoID: rev.RepoID, RevisionID: rev.ID, UserID: reader, Kind: "attestation", Verdict: "challenged", EvidenceURL: "https://example.org/run"}
	endorsement := &paper_model.Verification{RepoID: rev.RepoID, RevisionID: rev.ID, UserID: reader, Kind: "endorsement", Verdict: "endorsed"}
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	report.Relation = "collaborator"
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	assert.Equal(t, "unknown", report.Relation)
	require.NoError(t, paper_model.RemoveAuthorship(ctx, rev, reader, reader))
	relation, err := paper_model.RevisionRelation(ctx, rev.ID, reader, "unknown")
	require.NoError(t, err)
	assert.Equal(t, "collaborator", relation)
	require.NoError(t, db.DeleteBeans(ctx, &paper_model.Verification{ID: report.ID}))
	require.ErrorIs(t, paper_model.SaveVerification(ctx, endorsement), util.ErrPermissionDenied)
	report.ID, report.Relation, report.SelfReported = 0, "unknown", false
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	assert.Equal(t, "collaborator", report.Relation)
	stats, err := paper_model.VerificationCounts(ctx, rev, false)
	require.NoError(t, err)
	assert.EqualValues(t, 1, stats.Affiliated.Challenged)
}

func TestListAuthorships(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	const revisionID, publisher = 1, 2
	_, err := db.GetEngine(ctx).Insert(&[]paper_model.Authorship{
		{RevisionID: revisionID, UserID: 4, ObservedCollaborator: true},
		{RevisionID: revisionID, UserID: 5, Declared: true},
		{RevisionID: revisionID, UserID: 6, Byline: "A. Reader", PublisherConfirmed: true},
		{RevisionID: 2, UserID: 7, Declared: true},
	})
	require.NoError(t, err)
	for _, tc := range []struct {
		viewer, page, count, want int
	}{{publisher, 1, 2, 5}, {publisher, 2, 2, 6}, {5, 1, 1, 5}, {4, 1, 0, 0}} {
		rows, n, err := paper_model.ListAuthorships(ctx, revisionID, int64(tc.viewer), publisher, db.ListOptions{Page: tc.page, PageSize: 1})
		require.NoError(t, err)
		assert.EqualValues(t, tc.count, n)
		if tc.want == 0 {
			assert.Empty(t, rows)
		} else {
			require.Len(t, rows, 1)
			assert.EqualValues(t, tc.want, rows[0].UserID)
		}
	}
}
