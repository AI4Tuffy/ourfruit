// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
)

func DropRetiredForgeSchema(ctx context.Context, x base.EngineMigration) error {
	// Inspect before opening the transaction; SQLite can use a single connection.
	var columns []string
	for _, name := range []string{"is_fork", "fork_id", "num_forks", "is_template", "template_id"} {
		exists, err := x.Dialect().IsColumnExist(x.DB(), ctx, "repository", name)
		if err != nil {
			return err
		}
		if exists {
			columns = append(columns, name)
		}
	}

	sess := x.NewSession()
	defer sess.Close()
	if err := sess.Begin(); err != nil {
		return err
	}
	for _, col := range columns {
		if _, err := sess.Exec("DROP INDEX IF EXISTS `IDX_repository_" + col + "`"); err != nil {
			return err
		}
		if _, err := sess.Exec("ALTER TABLE `repository` DROP COLUMN `" + col + "`"); err != nil {
			return err
		}
	}
	for _, table := range []string{"hook_task", "webhook", "release", "deploy_key", "language_stat"} {
		if _, err := sess.Exec("DROP TABLE IF EXISTS `" + table + "`"); err != nil {
			return err
		}
	}
	return sess.Commit()
}
