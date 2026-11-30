// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDropRetiredForgeSchema(t *testing.T) {
	type Repository struct {
		ID         int64  `xorm:"pk"`
		Name       string `xorm:"INDEX"`
		ForkID     int64  `xorm:"INDEX"`
		IsFork     bool   `xorm:"INDEX"`
		TemplateID int64  `xorm:"INDEX"`
		IsTemplate bool   `xorm:"INDEX"`
		NumForks   int
	}
	type Release struct {
		ID int64 `xorm:"pk"`
	}
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(Repository), new(Release))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	_, err := x.Insert(&Repository{ID: 1, Name: "manuscript", IsFork: true})
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, DropRetiredForgeSchema(t.Context(), x))
	}
	has, err := x.IsTableExist("release")
	require.NoError(t, err)
	assert.False(t, has)
	for _, col := range []string{"is_fork", "fork_id", "num_forks", "is_template", "template_id"} {
		exists, err := x.Dialect().IsColumnExist(x.DB(), t.Context(), "repository", col)
		require.NoError(t, err)
		assert.False(t, exists, col)
	}
	var name string
	has, err = x.Table("repository").Where("id = ?", 1).Cols("name").Get(&name)
	require.NoError(t, err)
	require.True(t, has)
	assert.Equal(t, "manuscript", name)
}
