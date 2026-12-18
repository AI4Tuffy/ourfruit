// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/citationid"

	"xorm.io/xorm"
)

func AddReferenceWorkKeys(ctx context.Context, x base.EngineMigration) error {
	type PaperReference struct {
		ArXiv   string `xorm:"'arxiv' TEXT NOT NULL DEFAULT ''"`
		WorkKey string `xorm:"INDEX TEXT NOT NULL DEFAULT ''"`
	}
	if _, err := x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true, IgnoreConstrains: true}, new(PaperReference)); err != nil {
		return err
	}
	sess := x.NewSession()
	defer sess.Close()
	if err := sess.Begin(); err != nil {
		return err
	}
	// A renamed paper keeps its identity. Never infer the old target from today's URL.
	if _, err := sess.Exec(`UPDATE paper_reference SET work_key = COALESCE(
		(SELECT 'paper:' || CAST(repo_id AS TEXT) FROM paper_revision WHERE id = paper_reference.cited_revision_id), '')
		WHERE cited_revision_id > 0`); err != nil {
		return err
	}
	var after int64
	for ctx.Err() == nil {
		var rows []struct {
			ID  int64
			DOI string `xorm:"'doi'"`
		}
		if err := sess.Table("paper_reference").Select("id, doi").Where("id > ? AND doi <> '' AND paper = ''", after).Asc("id").Limit(500).Find(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return sess.Commit()
		}
		for _, row := range rows {
			after = row.ID
			if key := citationid.ExternalKey(row.DOI, ""); key != "" {
				if _, err := sess.Exec("UPDATE paper_reference SET work_key = ? WHERE id = ?", key, row.ID); err != nil {
					return err
				}
			}
		}
	}
	return ctx.Err()
}
