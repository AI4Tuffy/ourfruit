// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package gitdiff

import (
	"path/filepath"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/test"

	_ "github.com/AI4Tuffy/ourfruit/models"
	_ "github.com/AI4Tuffy/ourfruit/models/activities"

	"github.com/stretchr/testify/require"
)

func gitFixtureRepoPath(t *testing.T, name string) string {
	dir, err := test.GitTestReposDir()
	require.NoError(t, err)
	return filepath.Join(dir, name)
}

func TestMain(m *testing.M) {
	unittest.MainTest(m)
}
