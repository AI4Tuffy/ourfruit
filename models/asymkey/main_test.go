// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package asymkey

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m, &unittest.TestOptions{
		FixtureFiles: []string{
			"public_key.yml",
			"deploy_key.yml",
			"user.yml",
			"email_address.yml",
		},
		SkipRepoFixtures: true,
	})
}
