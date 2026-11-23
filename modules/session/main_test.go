// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package session

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"

	_ "github.com/AI4Tuffy/ourfruit/models"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{FixtureFiles: []string{}})
}
