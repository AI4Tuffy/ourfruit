// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddPaperFirstPublishedUnix(t *testing.T) {
	type PaperMetadata struct {
		ID                       int64 `xorm:"pk"`
		RepoID, LatestRevisionID int64
	}
	type PaperRevision struct {
		ID                    int64 `xorm:"pk"`
		RepoID, PublishedUnix int64
	}

	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(PaperMetadata), new(PaperRevision))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	_, err := x.Insert(&[]PaperMetadata{{1, 1, 11}, {2, 2, 0}})
	require.NoError(t, err)
	_, err = x.Insert(&[]PaperRevision{{10, 1, 100}, {11, 1, 200}})
	require.NoError(t, err)

	require.NoError(t, AddPaperFirstPublishedUnix(t.Context(), x))

	var first []int64
	require.NoError(t, x.Table("paper_metadata").Asc("id").Cols("first_published_unix").Find(&first))
	assert.Equal(t, []int64{100, 0}, first)
}
