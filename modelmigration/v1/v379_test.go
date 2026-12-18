// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/require"
)

func TestDropRepoIndexerStatus(t *testing.T) {
	type RepoIndexerStatus struct {
		ID     int64 `xorm:"pk"`
		RepoID int64
	}
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(RepoIndexerStatus))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	_, err := x.Insert(&RepoIndexerStatus{ID: 1, RepoID: 1})
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, DropRepoIndexerStatus(t.Context(), x))
		exists, err := x.IsTableExist("repo_indexer_status")
		require.NoError(t, err)
		require.False(t, exists)
	}
}
