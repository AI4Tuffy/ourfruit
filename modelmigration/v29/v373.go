// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"

	"xorm.io/xorm"
)

func AddPaperDiscussionToIssue(_ context.Context, x base.EngineMigration) error {
	type Issue struct {
		IsPaperDiscussion bool `xorm:"NOT NULL DEFAULT false"`
	}
	_, err := x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true, IgnoreConstrains: true}, new(Issue))
	return err
}
