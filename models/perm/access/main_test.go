// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package access_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"

	_ "github.com/AI4Tuffy/ourfruit/models"
	_ "github.com/AI4Tuffy/ourfruit/models/actions"
	_ "github.com/AI4Tuffy/ourfruit/models/activities"
	_ "github.com/AI4Tuffy/ourfruit/models/repo"
	_ "github.com/AI4Tuffy/ourfruit/models/user"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{SkipRepoFixtures: true})
}
