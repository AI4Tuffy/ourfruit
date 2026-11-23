// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"

	_ "github.com/AI4Tuffy/ourfruit/models"
	_ "github.com/AI4Tuffy/ourfruit/models/actions"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m)
}
