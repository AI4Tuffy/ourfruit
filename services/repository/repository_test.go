// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"testing"

	activities_model "github.com/AI4Tuffy/ourfruit/models/activities"
	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAttachLinkedTypeAndRepoID(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	rev := &paper_model.Revision{
		RepoID:   1,
		Version:  1,
		TagName:  "paper-0000000000000000000000000000000000000001",
		CommitID: "0000000000000000000000000000000000000001",
	}
	require.NoError(t, db.Insert(t.Context(), rev))
	linkedRevAttach := &repo_model.Attachment{
		UUID:      "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a99",
		RepoID:    1,
		ReleaseID: rev.ID,
		Name:      "paper.pdf",
	}
	require.NoError(t, db.Insert(t.Context(), linkedRevAttach))

	testCases := []struct {
		name             string
		attachID         int64
		expectedUnitType unit.Type
		expectedRepoID   int64
	}{
		{"LinkedIssue", 1, unit.TypeIssues, 1},
		{"LinkedComment", 3, unit.TypePullRequests, 1},
		{"LinkedPaperRevision", linkedRevAttach.ID, unit.TypeCode, 1},
		{"Notlinked", 10, unit.TypeInvalid, 0},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			attach, err := repo_model.GetAttachmentByID(t.Context(), tc.attachID)
			assert.NoError(t, err)
			unitType, repoID, err := GetAttachmentLinkedTypeAndRepoID(t.Context(), attach)
			assert.NoError(t, err)
			assert.Equal(t, tc.expectedUnitType, unitType)
			assert.Equal(t, tc.expectedRepoID, repoID)
		})
	}
}

func TestUpdateRepositoryVisibilityChanged(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())

	// Get sample repo and change visibility
	repo, err := repo_model.GetRepositoryByID(t.Context(), 9)
	assert.NoError(t, err)
	repo.IsPrivate = true

	// Update it
	err = updateRepository(t.Context(), repo, true)
	assert.NoError(t, err)

	// Check visibility of action has become private
	act := activities_model.Action{}
	_, err = db.GetEngine(t.Context()).ID(3).Get(&act)

	assert.NoError(t, err)
	assert.True(t, act.IsPrivate)
}

func TestMakeRepoPrivateClearsWatches(t *testing.T) {
	for _, name := range []string{"MakeRepoPrivate", "updateRepository"} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, unittest.PrepareTestDatabase())

			repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
			assert.False(t, repo.IsPrivate)

			watchers, err := repo_model.GetRepoWatchers(t.Context(), repo.ID, db.ListOptions{Page: 1})
			require.NoError(t, err)
			require.NotEmpty(t, watchers)

			if name == "MakeRepoPrivate" {
				assert.NoError(t, MakeRepoPrivate(t.Context(), repo, true))
			} else {
				repo.IsPrivate = true
				require.NoError(t, updateRepository(t.Context(), repo, true))
			}

			watchers, err = repo_model.GetRepoWatchers(t.Context(), repo.ID, db.ListOptions{Page: 1})
			assert.NoError(t, err)
			assert.Empty(t, watchers)

			updatedRepo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: repo.ID})
			if name == "MakeRepoPrivate" {
				assert.True(t, updatedRepo.IsPrivate)
			}
			assert.Zero(t, updatedRepo.NumWatches)
		})
	}
}
