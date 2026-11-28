// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
)

func AddPaperCitationTable(_ context.Context, x base.EngineMigration) error {
	type PaperCitation struct {
		ID             int64              `xorm:"pk autoincr"`
		RepoID         int64              `xorm:"INDEX NOT NULL"`
		ReleaseID      int64              `xorm:"UNIQUE(s) NOT NULL"`
		CitedRepoID    int64              `xorm:"INDEX NOT NULL"`
		CitedReleaseID int64              `xorm:"UNIQUE(s) INDEX NOT NULL"`
		Relation       string             `xorm:"VARCHAR(20) NOT NULL"`
		CreatedUnix    timeutil.TimeStamp `xorm:"created"`
	}
	return x.Sync(new(PaperCitation))
}
