// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"os"
	"path/filepath"
	"testing"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBackfillManuscripts(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	ctx := t.Context()
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 3})
	repo.DefaultBranch = "main"
	const tail = "\nabstract: Summary\nreferences:\n  - doi: 10.1000/external\n  - paper: user2/repo1\n---\nBody\n"
	gitRepo, first := commitPaperTree(t, map[string]string{ManuscriptPath: "---\ntitle: First" + tail})
	edit := func(title string) string {
		t.Helper()
		dir := gitRepo.GitRepoLocation()
		require.NoError(t, os.WriteFile(filepath.Join(dir, ManuscriptPath), []byte("---\ntitle: "+title+tail), 0o644))
		_, _, commitErr := gitcmd.NewCommand("-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-am", "Update manuscript").WithDir(dir).RunStdString(ctx)
		require.NoError(t, commitErr)
		id, err := gitRepo.GetBranchCommitID(ctx, repo.DefaultBranch)
		require.NoError(t, err)
		return id
	}

	v1, err := paper_model.CreatePaperRevision(ctx, &paper_model.Revision{RepoID: repo.ID, CommitID: first.ID.String()})
	require.NoError(t, err)
	require.NoError(t, paper_model.ReplacePaperCitations(ctx, v1.ID, []*paper_model.Citation{
		{RepoID: repo.ID, ReleaseID: v1.ID, CitedRepoID: 1, CitedReleaseID: 1, Relation: paper_model.PaperCitationCites},
	}))
	v2, err := paper_model.CreatePaperRevision(ctx, &paper_model.Revision{RepoID: repo.ID, CommitID: edit("Second")})
	require.NoError(t, err)
	newTarget, err := paper_model.CreatePaperRevision(ctx, &paper_model.Revision{RepoID: 1, CommitID: "new-target"})
	require.NoError(t, err)
	draftID := edit("Working: draft")
	require.NoError(t, paper_model.SaveManuscript(ctx, &paper_model.Manuscript{RepoID: repo.ID, CommitID: draftID}))
	ids, err := manuscriptsToBackfill(ctx, 2)
	require.NoError(t, err)
	assert.Contains(t, ids, repo.ID)
	require.NoError(t, backfillRepository(ctx, repo, gitRepo))

	load := func(revisionID int64) *paper_model.Manuscript {
		t.Helper()
		m, err := paper_model.GetManuscript(ctx, repo.ID, revisionID)
		require.NoError(t, err)
		require.Len(t, m.References, 2)
		assert.Equal(t, "10.1000/external", m.References[0].DOI)
		return m
	}
	firstSnapshot := load(v1.ID)
	assert.Equal(t, "First", firstSnapshot.Title)
	assert.Equal(t, int64(1), firstSnapshot.References[1].CitedRevisionID)
	secondSnapshot := load(v2.ID)
	assert.Equal(t, "Second", secondSnapshot.Title)
	assert.Zero(t, secondSnapshot.References[1].CitedRevisionID)
	draft := load(0)
	assert.Equal(t, draftID, draft.CommitID)
	assert.Equal(t, "Working: draft", draft.Title)
	assert.Equal(t, "Summary", draft.Abstract)
	assert.Equal(t, newTarget.ID, draft.References[1].CitedRevisionID)

	require.NoError(t, backfillRepository(ctx, repo, gitRepo))
	assert.Equal(t, firstSnapshot, load(v1.ID))
	assert.Equal(t, draft, load(0))
	edit("Updated")
	require.NoError(t, SyncPaperMetadata(ctx, repo, gitRepo))
	assert.Equal(t, "Updated", load(0).Title)
	assert.Equal(t, secondSnapshot, load(v2.ID))
	search, err := paper_model.GetPaperMetadataByRepoIDs(ctx, []int64{repo.ID})
	require.NoError(t, err)
	assert.Equal(t, "Second", search[repo.ID].Title)
	assert.Equal(t, v2.ID, search[repo.ID].LatestRevisionID)

	repo.IsEmpty = true
	require.NoError(t, SyncPaperMetadata(ctx, repo, nil))
	_, err = paper_model.GetManuscript(ctx, repo.ID, 0)
	require.ErrorIs(t, err, util.ErrNotExist)
	assert.Equal(t, firstSnapshot, load(v1.ID))
}
