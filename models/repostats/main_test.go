// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repostats

import (
	"testing"

	activities_model "github.com/AI4Tuffy/ourfruit/models/activities"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"

	_ "github.com/AI4Tuffy/ourfruit/models/actions"
	_ "github.com/AI4Tuffy/ourfruit/models/system"

	"github.com/stretchr/testify/assert"
)

// TestFixturesAreConsistent assert that test fixtures are consistent
func TestFixturesAreConsistent(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	unittest.CheckConsistencyFor(t,
		&user_model.User{},
		&repo_model.Repository{},
		&organization.Team{},
		&activities_model.Action{})
}

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{SkipRepoFixtures: true})
}
