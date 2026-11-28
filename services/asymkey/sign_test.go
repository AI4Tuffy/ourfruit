// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package asymkey

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserHasPubkeys(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	has, err := userHasPubkeys(t.Context(), 2)
	require.NoError(t, err)
	assert.True(t, has)
	has, err = userHasPubkeys(t.Context(), 1)
	require.NoError(t, err)
	assert.False(t, has)
}
