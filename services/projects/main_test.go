// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package project

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"

	_ "github.com/AI4Tuffy/ourfruit/models/actions"
	_ "github.com/AI4Tuffy/ourfruit/models/activities"
)

var labelChanges = &labelChangeRecorder{}

func TestMain(m *testing.M) {
	notify_service.RegisterNotifier(labelChanges)
	unittest.MainTest(m)
}
