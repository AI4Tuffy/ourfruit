// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/citationid"

	"xorm.io/builder"
	"xorm.io/xorm"
)

type ExternalCitationEdge struct {
	RepoID, RevisionID  int64
	Position            int
	WorkKey, DOI, ArXiv string
}

// Limit distinct external works, retaining every connection to a selected work.
func FindExternalCitationEdges(ctx context.Context, doer *user_model.User, repoIDs []int64, limit int) ([]*ExternalCitationEdge, error) {
	if len(repoIDs) == 0 || limit <= 0 {
		return nil, nil
	}
	refs := func() *xorm.Session {
		return db.GetEngine(ctx).Table("paper_reference").
			Join("INNER", "paper_manuscript", "paper_manuscript.id = paper_reference.manuscript_id").
			Where(builder.In("paper_manuscript.repo_id", repoIDs).And(
				builder.In("paper_manuscript.repo_id", accessibleRepoIDs(doer)),
				builder.In("paper_manuscript.revision_id", currentPublicationIDs()))).
			And("(work_key LIKE 'doi:%' OR work_key LIKE 'arxiv:%')")
	}
	var keys []string
	err := refs().Select("work_key").GroupBy("work_key").
		OrderBy("MAX(CASE WHEN paper_manuscript.repo_id = ? THEN 1 ELSE 0 END) DESC, COUNT(DISTINCT paper_manuscript.repo_id) DESC, MIN(paper_reference.position), work_key", repoIDs[0]).
		Limit(limit).Find(&keys)
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	var rows []*ExternalCitationEdge
	err = refs().Select("paper_manuscript.repo_id, paper_manuscript.revision_id, MIN(paper_reference.position) AS position, work_key").In("work_key", keys).
		GroupBy("paper_manuscript.repo_id, paper_manuscript.revision_id, work_key").Asc("paper_manuscript.repo_id").Find(&rows)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b *ExternalCitationEdge) int {
		return cmp.Compare(slices.Index(keys, a.WorkKey), slices.Index(keys, b.WorkKey))
	})
	for _, row := range rows {
		kind, value, _ := strings.Cut(row.WorkKey, ":")
		if kind == "doi" {
			row.DOI = citationid.NormalizeDOI(value)
		} else {
			row.ArXiv = citationid.NormalizeArXiv(value)
		}
	}
	return rows, nil
}
