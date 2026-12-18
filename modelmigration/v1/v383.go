// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
)

// RemoveExternalTrackerUnits turns discussions back on for papers that only had an external tracker and drops its settings.
func RemoveExternalTrackerUnits(_ context.Context, x base.EngineMigration) error {
	for _, sql := range []string{
		// extra access granted to the tracker link must not open up the discussions
		"UPDATE repo_unit SET type = 2, config = '{}', anonymous_access_mode = 0, everyone_access_mode = 0 WHERE type = 7 AND repo_id NOT IN (SELECT repo_id FROM repo_unit WHERE type = 2)",
		"DELETE FROM repo_unit WHERE type = 7",
		"DELETE FROM team_unit WHERE type = 7",
	} {
		if _, err := x.Exec(sql); err != nil {
			return err
		}
	}
	return nil
}
