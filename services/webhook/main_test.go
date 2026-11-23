// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package webhook

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/setting"

	_ "github.com/AI4Tuffy/ourfruit/models"
	_ "github.com/AI4Tuffy/ourfruit/models/actions"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{
		SetUp: func() error {
			setting.Webhook.AllowedHostList = "loopback:*"
			setting.LoadQueueSettings()
			return Init()
		},
	})
}
