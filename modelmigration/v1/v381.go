// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"

	"xorm.io/xorm"
)

func AddPaperFirstPublishedUnix(_ context.Context, x base.EngineMigration) error {
	// Instances without the table get it, empty, from the model sync after migrations.
	if exists, err := x.IsTableExist("paper_metadata"); err != nil || !exists {
		return err
	}
	type PaperMetadata struct {
		FirstPublishedUnix int64 `xorm:"NOT NULL DEFAULT 0"`
	}
	if _, err := x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true, IgnoreConstrains: true}, new(PaperMetadata)); err != nil {
		return err
	}
	_, err := x.Exec(`UPDATE paper_metadata SET first_published_unix =
		(SELECT COALESCE(MIN(published_unix), 0) FROM paper_revision WHERE paper_revision.repo_id = paper_metadata.repo_id)
		WHERE latest_revision_id > 0`)
	return err
}
