// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
)

func AddPaperManuscriptTables(_ context.Context, x base.EngineMigration) error {
	type PaperManuscript struct {
		ID         int64  `xorm:"pk autoincr"`
		RepoID     int64  `xorm:"UNIQUE(snapshot) NOT NULL"`
		RevisionID int64  `xorm:"UNIQUE(snapshot) NOT NULL DEFAULT 0"`
		CommitID   string `xorm:"VARCHAR(64) NOT NULL"`
		Title      string `xorm:"TEXT NOT NULL"`
		Abstract   string `xorm:"TEXT NOT NULL"`
	}

	type PaperReference struct {
		ID              int64  `xorm:"pk autoincr"`
		ManuscriptID    int64  `xorm:"UNIQUE(entry) NOT NULL"`
		Position        int    `xorm:"UNIQUE(entry) NOT NULL"`
		Paper           string `xorm:"TEXT NOT NULL"`
		Version         string `xorm:"TEXT NOT NULL"`
		Relation        string `xorm:"TEXT NOT NULL"`
		DOI             string `xorm:"'doi' TEXT NOT NULL"`
		CitedRevisionID int64  `xorm:"INDEX NOT NULL DEFAULT 0"`
	}
	return x.Sync(new(PaperManuscript), new(PaperReference))
}
