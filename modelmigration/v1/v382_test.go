// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResetGeneratedAvatars(t *testing.T) {
	type User struct {
		ID              int64 `xorm:"pk"`
		Name            string
		Email           string
		Avatar          string
		UseCustomAvatar bool
	}

	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(User))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	_, err := x.Insert(&[]User{
		{1, "user", "user@example.com", "generated", false},
		{2, "uploader", "", "uploaded", true},
		{3, "org", "", "4e6a3c1b7bea3485c75a664c4d6bd674530dacf15dc630153394f05096ebb6b7", true},
	})
	require.NoError(t, err)

	require.NoError(t, ResetGeneratedAvatars(t.Context(), x))

	var avatars []string
	require.NoError(t, x.Table("user").Asc("id").Cols("avatar").Find(&avatars))
	assert.Equal(t, []string{"", "uploaded", ""}, avatars)
}
