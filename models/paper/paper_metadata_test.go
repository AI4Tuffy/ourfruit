// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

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

func TestPublicPaperFeedOrderAndEvidence(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	var revisions []*paper_model.Revision
	for _, repoID := range []int64{33, 1} {
		rev := &paper_model.Revision{RepoID: repoID, Version: 2, PublishedUnix: 1700000000, EvidenceAssessed: true, EvidenceLevel: 2}
		require.NoError(t, db.Insert(ctx, rev))
		require.NoError(t, paper_model.UpsertPaperMetadata(ctx, &paper_model.Metadata{
			RepoID: repoID, LatestRevisionID: rev.ID, LatestPublishedUnix: rev.PublishedUnix, FirstPublishedUnix: rev.PublishedUnix,
		}))
		revisions = append(revisions, rev)
	}
	feed := func(view string) []int64 {
		t.Helper()
		opts := repo_model.SearchRepoOptions{}
		require.NoError(t, opts.SetPaperView(view, ""))
		repos, _, err := repo_model.SearchRepository(ctx, opts)
		require.NoError(t, err)
		return repos.IDs()
	}
	sameSecond := []int64{33, 1}
	assert.Equal(t, sameSecond, feed("latest"))
	assert.Equal(t, sameSecond, feed("materials"))

	target := revisions[1]
	card := func() *api.PaperReportSummary {
		t.Helper()
		summaries, err := paper_model.PublicFeedReportSummaries(ctx, repo_model.RepositoryList{{ID: 1}}, map[int64]*paper_model.Metadata{1: {LatestRevisionID: target.ID}})
		require.NoError(t, err)
		return summaries[target.ID]
	}
	require.NoError(t, db.Insert(ctx, &paper_model.DiscussionAnchor{IssueID: 1, CommitID: target.CommitID, TopicType: "challenge"}))
	assert.Equal(t, int64(1), *card().OpenChallenges)
	report := &paper_model.Verification{RepoID: 1, RevisionID: target.ID, UserID: 2, Kind: "attestation", Verdict: "falsified", DiscussionID: 1, Relation: "publisher"}
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	assert.Equal(t, []int64{1}, feed("challenges"))

	_, err := db.GetEngine(ctx).Exec("DELETE FROM repo_unit WHERE repo_id = ? AND type = ?", 1, unit.TypeIssues)
	require.NoError(t, err)
	assert.Empty(t, feed("challenges"))
	assert.Nil(t, card().OpenChallenges)
	assert.Zero(t, card().Falsified)
	report.EvidenceURL = "https://example.org/results"
	require.NoError(t, paper_model.SaveVerification(ctx, report))
	assert.Equal(t, int64(1), card().Falsified)
	assert.Equal(t, []int64{1}, feed("challenges"))
	assert.Equal(t, sameSecond, feed("materials"))
	assert.Equal(t, sameSecond, feed("latest"))

	_, err = db.GetEngine(ctx).Exec("UPDATE paper_revision SET retracted_unix = 1 WHERE id = ?", target.ID)
	require.NoError(t, err)
	assert.Empty(t, feed("challenges"))
	assert.Equal(t, []int64{33}, feed("latest"))
}
