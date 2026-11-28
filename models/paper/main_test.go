// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"

	_ "github.com/AI4Tuffy/ourfruit/models" // register table model
	_ "github.com/AI4Tuffy/ourfruit/models/activities"
	_ "github.com/AI4Tuffy/ourfruit/models/paper"       // register table model
	_ "github.com/AI4Tuffy/ourfruit/models/perm/access" // register table model
	_ "github.com/AI4Tuffy/ourfruit/models/repo"        // register table model
	_ "github.com/AI4Tuffy/ourfruit/models/user"        // register table model
)

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{SkipRepoFixtures: true})
}
