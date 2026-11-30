// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"fmt"
	"time"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

var PaperViews = []string{"battle_tested", "hot_unverified", "challenges", "latest"}

const (
	latestPaperID      = "(SELECT latest_revision_id FROM paper_metadata WHERE repo_id = repository.id)"
	paperReproductions = "(SELECT COUNT(*) FROM paper_verification WHERE revision_id = " + latestPaperID + " AND NOT self_reported AND verdict = 'reproduced')"
)

func (o *SearchRepoOptions) SetPaperView(view, minimum string) error {
	o.Private = false
	o.AllLimited = false
	o.PublishedOnly = true
	o.IncludePaperMetadata = true
	o.PaperView = view
	switch minimum {
	case "", "L0":
		o.MinEvidence = 0
	case "L1":
		o.MinEvidence = 1
	case "L2":
		o.MinEvidence = 2
	default:
		return util.ErrInvalidArgument
	}
	latest := OrderByFlatMap["latestpublished"]
	switch view {
	case "latest":
		if o.OrderBy == "" {
			o.OrderBy = latest
		}
	case "battle_tested":
		o.MinEvidence = 2
		o.OrderBy = db.SearchOrderBy(paperReproductions + " DESC, " + latest.String())
	case "hot_unverified":
		o.MinEvidence = 2
		cutoff := timeutil.TimeStampNow().Add(-int64(7 * 24 * time.Hour / time.Second))
		o.OrderBy = db.SearchOrderBy(fmt.Sprintf("(SELECT COUNT(*) FROM star WHERE repo_id = repository.id AND created_unix >= %d) DESC, %s", cutoff, latest.String()))
	case "challenges":
		o.MinEvidence = max(1, o.MinEvidence)
		o.OrderBy = latest
	default:
		return util.ErrInvalidArgument
	}
	return nil
}

func OpenPaperChallenges(columns string) *builder.Builder {
	return builder.Select(columns).From("paper_discussion_anchor", "a").Join("INNER", "issue", "issue.id = a.issue_id").
		Where(builder.Eq{"a.topic_type": "challenge", "a.resolved_revision_id": 0, "a.self_reported": false, "issue.is_closed": false})
}

func paperViewCondition(o SearchRepoOptions) builder.Cond {
	cond := builder.Gte{"r.evidence_level": o.MinEvidence}.And(builder.Eq{"r.retracted_unix": 0})
	disputes := builder.Select("revision_id").From("paper_verification").Where(builder.Eq{"self_reported": false}.And(builder.In("verdict", "challenged", "falsified")))
	reproduced := builder.Select("revision_id").From("paper_verification").Where(builder.Eq{"self_reported": false, "verdict": "reproduced"})
	issuesEnabled := builder.Select("id").From("repo_unit").Where(builder.Expr("repo_id = r.repo_id").And(builder.Eq{"type": unit.TypeIssues}, builder.NotIn("type", unit.DisabledRepoUnitsGet())))
	open := builder.Exists(OpenPaperChallenges("1").And(builder.Expr("issue.repo_id = r.repo_id AND a.commit_id = r.commit_id")))
	inDispute := builder.In("r.id", disputes).Or(open.And(builder.Exists(issuesEnabled)))
	switch o.PaperView {
	case "battle_tested":
		cond = cond.And(builder.In("r.id", reproduced), builder.Not{inDispute})
	case "hot_unverified":
		cond = cond.And(builder.NotIn("r.id", reproduced), builder.Not{inDispute})
	case "challenges":
		cond = cond.And(inDispute)
	}
	return builder.In("repository.id", builder.Select("m.repo_id").From("paper_metadata", "m").
		Join("INNER", "paper_revision r", "r.id = m.latest_revision_id").Where(cond))
}
