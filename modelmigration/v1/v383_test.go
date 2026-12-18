// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoveExternalTrackerUnits(t *testing.T) {
	type RepoUnit struct {
		ID                  int64
		RepoID              int64
		Type                int
		Config              string `xorm:"TEXT"`
		AnonymousAccessMode int    `xorm:"NOT NULL DEFAULT 0"`
		EveryoneAccessMode  int    `xorm:"NOT NULL DEFAULT 0"`
	}
	type TeamUnit struct {
		ID   int64
		Type int
	}

	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(RepoUnit), new(TeamUnit))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	_, err := x.Insert(&[]RepoUnit{
		{1, 1, 7, `{"ExternalTrackerURL":"https://tracker.example"}`, 1, 1},
		{2, 2, 2, `{"CreationRestriction":"member"}`, 0, 1},
		{3, 2, 7, `{}`, 0, 0},
	}, &[]TeamUnit{{1, 2}, {2, 7}})
	require.NoError(t, err)

	require.NoError(t, RemoveExternalTrackerUnits(t.Context(), x))

	var repoUnits []RepoUnit
	require.NoError(t, x.Asc("id").Find(&repoUnits))
	assert.Equal(t, []RepoUnit{
		{1, 1, 2, `{}`, 0, 0},
		{2, 2, 2, `{"CreationRestriction":"member"}`, 0, 1},
	}, repoUnits)
	var teamUnits []TeamUnit
	require.NoError(t, x.Find(&teamUnits))
	assert.Equal(t, []TeamUnit{{1, 2}}, teamUnits)
}
