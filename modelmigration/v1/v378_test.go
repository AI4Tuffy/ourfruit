// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStructurePaperDiscussionAnchors(t *testing.T) {
	type Repository struct {
		ID              int64 `xorm:"pk"`
		OwnerName, Name string
	}
	type Issue struct {
		ID      int64 `xorm:"pk"`
		RepoID  int64
		Content string `xorm:"TEXT"`
		IsPull  bool
	}
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Repository), new(Issue))
	defer cleanup()
	defer test.MockVariableValue(&setting.AppURL, "https://papers.example/sub/")()
	repo := &Repository{ID: 1, OwnerName: "lab", Name: "study"}
	_, err := x.Insert(repo)
	require.NoError(t, err)
	sha := strings.Repeat("a", 40)
	footer := "<https://papers.example/sub/lab/study?paper_commit=" + sha + "#paper-table-1>"
	rows := []Issue{{1, 1, "Question\n\n" + footer, false}, {2, 1, footer, false}, {3, 1, strings.Replace(footer, "papers.example", "other.example", 1), false}, {4, 1, footer, true}, {5, 1, "Quoted " + footer, false}}
	_, err = x.Insert(&rows)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, StructurePaperDiscussionAnchors(t.Context(), x))
	}
	var anchors []struct {
		IssueID                       int64
		Section, CommitID, AnchorKind string
	}
	require.NoError(t, x.Table("paper_discussion_anchor").Asc("issue_id").Find(&anchors))
	require.Len(t, anchors, 2)
	for i, a := range anchors {
		assert.EqualValues(t, i+1, a.IssueID)
		assert.Equal(t, sha, a.CommitID)
		assert.Equal(t, "paper-table-1", a.Section)
		assert.Equal(t, "table", a.AnchorKind)
	}
	var got []Issue
	require.NoError(t, x.Asc("id").Find(&got))
	require.Len(t, got, len(rows))
	assert.Equal(t, "Question", got[0].Content)
	assert.Empty(t, got[1].Content)
	assert.Equal(t, rows[2:], got[2:])
}
