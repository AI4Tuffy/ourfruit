// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package issue

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"

	_ "github.com/AI4Tuffy/ourfruit/models"
	_ "github.com/AI4Tuffy/ourfruit/models/actions"
)

var labelChanges = &labelChangeRecorder{}

func TestMain(m *testing.M) {
	notify_service.RegisterNotifier(labelChanges)
	unittest.MainTest(m)
}
