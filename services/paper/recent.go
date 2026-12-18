// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
)

// RecentPapers are the most recently updated papers of an owner
type RecentPapers struct {
	Repos    repo_model.RepositoryList
	Metadata map[int64]*paper_model.Metadata
	Total    int64
}

// FindRecentPapers lists the papers the owner owns or co-authors, most recently updated first.
func FindRecentPapers(ctx context.Context, doer *user_model.User, ownerID int64, limit int) (*RecentPapers, error) {
	repos, total, err := repo_model.SearchRepository(ctx, repo_model.SearchRepoOptions{
		ListOptions: db.ListOptions{PageSize: limit},
		Actor:       doer,
		OwnerID:     ownerID,
		Private:     true,
		Archived:    optional.Some(false),
		OrderBy:     "COALESCE(repository.updated_unix, 0) DESC, repository.id DESC",
	})
	if err != nil {
		return nil, err
	}
	metas, err := paper_model.GetPaperMetadataByRepoIDs(ctx, repos.IDs())
	if err != nil {
		return nil, err
	}
	return &RecentPapers{Repos: repos, Metadata: metas, Total: total}, nil
}
