// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassifyPaperReports(t *testing.T) {
	type PaperVerification struct {
		ID                                       int64 `xorm:"pk"`
		RepoID, RevisionID, UserID, DiscussionID int64
		UpdatedUnix                              int64
		EvidenceURL                              string
		SelfReported                             bool
	}
	type Repository struct {
		ID              int64 `xorm:"pk"`
		OwnerName, Name string
	}
	type PaperRevision struct {
		ID          int64 `xorm:"pk"`
		PublisherID int64
		CommitID    string
	}
	type Issue struct {
		ID            int64 `xorm:"pk"`
		RepoID, Index int64
	}
	type PaperDiscussionAnchor struct {
		IssueID  int64 `xorm:"pk"`
		CommitID string
	}

	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(PaperVerification), new(Repository), new(PaperRevision), new(Issue), new(PaperDiscussionAnchor))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	defer test.MockVariableValue(&setting.AppURL, "https://papers.example/sub/")()
	_, err := x.Insert(&Repository{1, "lab", "atlas"}, &PaperRevision{1, 5, "abc"}, &Issue{12, 1, 2}, &PaperDiscussionAnchor{12, "abc"})
	require.NoError(t, err)
	_, err = x.Insert(&[]PaperVerification{
		{1, 1, 1, 5, 0, 100, "https://papers.example/sub/lab/atlas/discussions/2", false},
		{2, 1, 1, 6, 0, 101, "https://papers.example/sub/lab/other/issues/2", true},
		{3, 1, 1, 7, 0, 102, "https://external.example/result", true},
	})
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, ClassifyPaperReports(t.Context(), x))
	}
	var rows []struct {
		Relation      string
		LocalEvidence bool
		DiscussionID  int64
		SelfReported  bool
	}
	require.NoError(t, x.Table("paper_verification").Asc("id").Find(&rows))
	require.Len(t, rows, 3)
	assert.Equal(t, "publisher", rows[0].Relation)
	assert.True(t, rows[0].LocalEvidence)
	assert.EqualValues(t, 12, rows[0].DiscussionID)
	assert.Equal(t, "unknown", rows[1].Relation)
	assert.True(t, rows[1].LocalEvidence)
	assert.Zero(t, rows[1].DiscussionID)
	assert.True(t, rows[1].SelfReported)
	assert.False(t, rows[2].LocalEvidence)
	assert.Equal(t, "unknown", rows[2].Relation)
	assert.True(t, rows[2].SelfReported)
	_, err = x.Exec("UPDATE paper_verification SET relation = 'collaborator' WHERE id = 3")
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, ClassifyPaperReports(t.Context(), x))
	}
	var observed []struct {
		UserID               int64
		ObservedCollaborator bool
	}
	require.NoError(t, x.Table("paper_authorship").Find(&observed))
	require.Len(t, observed, 1)
	assert.EqualValues(t, 7, observed[0].UserID)
	assert.True(t, observed[0].ObservedCollaborator)
}
