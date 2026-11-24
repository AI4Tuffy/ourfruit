// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
)

func AddPaperMetadataTable(_ context.Context, x base.EngineMigration) error {
	type PaperMetadata struct {
		ID                  int64              `xorm:"pk autoincr"`
		RepoID              int64              `xorm:"UNIQUE NOT NULL"`
		Title               string             `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
		LowerTitle          string             `xorm:"VARCHAR(255) INDEX NOT NULL DEFAULT ''"`
		Authors             []string           `xorm:"JSON TEXT"`
		LowerAuthors        string             `xorm:"TEXT"`
		Abstract            string             `xorm:"TEXT"`
		LatestRevisionID    int64              `xorm:"INDEX NOT NULL DEFAULT 0"`
		LatestPublishedUnix timeutil.TimeStamp `xorm:"INDEX NOT NULL DEFAULT 0"`
		UpdatedUnix         timeutil.TimeStamp `xorm:"updated"`
	}
	return x.Sync(new(PaperMetadata))
}
