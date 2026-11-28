// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/models/unit"
)

// IsDependenciesEnabled returns if dependencies are enabled and returns the setting (allowed to use only internal or both internal and external)
func (repo *Repository) IsDependenciesEnabled(ctx context.Context) bool {
	u, err := repo.GetUnit(ctx, unit.TypeIssues)
	if err != nil {
		return false
	}
	return u.IssuesConfig().EnableDependencies
}
