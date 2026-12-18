// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"slices"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"xorm.io/builder"
)

// PublicFeedReportSummaries counts the records an anonymous reader can open from each feed card.
func PublicFeedReportSummaries(ctx context.Context, repos repo_model.RepositoryList, metadata map[int64]*Metadata) (map[int64]*api.PaperReportSummary, error) {
	ids := make([]int64, 0, len(repos))
	for _, repo := range repos {
		if meta := metadata[repo.ID]; meta != nil {
			ids = append(ids, meta.LatestRevisionID)
		}
	}
	summaries, err := ReportSummaries(ctx, ids, repo_model.PaperUnitEnabled("paper_verification.repo_id", unit.TypeIssues))
	if err != nil {
		return nil, err
	}
	for batch := range slices.Chunk(ids, db.DefaultMaxInSize) {
		open := repo_model.OpenPaperChallenges("issue.repo_id, a.commit_id, a.issue_id")
		query := builder.Select("r.id, COUNT(c.issue_id) AS total").From("paper_revision", "r").
			LeftJoin(builder.As(open, "c"), "c.repo_id = r.repo_id AND c.commit_id = r.commit_id").
			Where(builder.In("r.id", batch).And(repo_model.PaperUnitEnabled("r.repo_id", unit.TypeIssues))).GroupBy("r.id")
		var counts []struct{ ID, Total int64 }
		if err := db.GetEngine(ctx).SQL(query).Find(&counts); err != nil {
			return nil, err
		}
		for _, count := range counts {
			summaries[count.ID].OpenChallenges = &count.Total
		}
	}
	return summaries, nil
}
