// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package auth_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"

	_ "github.com/AI4Tuffy/ourfruit/models"
	_ "github.com/AI4Tuffy/ourfruit/models/actions"
	_ "github.com/AI4Tuffy/ourfruit/models/activities"
	_ "github.com/AI4Tuffy/ourfruit/models/auth"
	_ "github.com/AI4Tuffy/ourfruit/models/perm/access"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{SkipRepoFixtures: true})
}
