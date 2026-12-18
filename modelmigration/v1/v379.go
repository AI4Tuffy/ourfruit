// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
)

func DropRepoIndexerStatus(_ context.Context, x base.EngineMigration) error {
	return x.DropTables("repo_indexer_status")
}
