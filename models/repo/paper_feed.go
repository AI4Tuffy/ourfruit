// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

var (
	PaperViews          = []string{"latest", "materials", "challenges"}
	ErrPaperViewRetired = errors.New("paper_view_retired")
)

// Publishing a new version must not move a paper back to the top, so feeds use the first publication date.
const (
	paperFeedOrder             db.SearchOrderBy = "(SELECT first_published_unix FROM paper_metadata WHERE repo_id = repository.id) DESC, repository.id DESC"
	SearchOrderByPaperRevision db.SearchOrderBy = "(SELECT latest_published_unix FROM paper_metadata WHERE repo_id = repository.id) DESC"
	SearchOrderByPaperTitle    db.SearchOrderBy = "(SELECT LOWER(title) FROM paper_metadata WHERE repo_id = repository.id) ASC"
)

func (o *SearchRepoOptions) SetPaperView(view, minimum string) error {
	o.Private = false
	o.AllLimited = false
	o.PublishedOnly = true
	o.IncludePaperMetadata = true
	o.PriorityOwnerID = 0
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
	switch view {
	case "latest", "challenges":
	case "materials":
		o.MinEvidence = 2
	case "battle_tested", "hot_unverified":
		return ErrPaperViewRetired
	default:
		return util.ErrInvalidArgument
	}
	if o.OrderBy == "" || o.OrderBy == SearchOrderByLatestPublished {
		o.OrderBy = paperFeedOrder
	} else {
		o.OrderBy += ", " + paperFeedOrder
	}
	return nil
}

func OpenPaperChallenges(columns string) *builder.Builder {
	return builder.Select(columns).From("paper_discussion_anchor", "a").Join("INNER", "issue", "issue.id = a.issue_id").
		Where(builder.Eq{"a.topic_type": "challenge", "a.resolved_revision_id": 0, "issue.is_closed": false})
}

// PaperReportVisible applies the same evidence visibility to lists, counts and discovery.
func PaperReportVisible(issuesReadable builder.Cond) builder.Cond {
	linked := builder.Select("1").From("issue").Where(builder.Expr("issue.id = paper_verification.discussion_id AND issue.repo_id = paper_verification.repo_id"))
	return builder.Or(builder.Eq{"paper_verification.kind": "endorsement"},
		builder.Neq{"paper_verification.evidence_url": ""}.And(builder.Eq{"paper_verification.local_evidence": false}),
		issuesReadable.And(builder.Exists(linked)))
}

// PaperUnitEnabled checks unit availability on a repository already known to be public.
func PaperUnitEnabled(repoIDColumn string, unitType unit.Type) builder.Cond {
	return builder.Exists(builder.Select("1").From("repo_unit").Where(builder.Expr("repo_unit.repo_id = "+repoIDColumn).
		And(builder.Eq{"repo_unit.type": unitType}, builder.NotIn("repo_unit.type", unit.DisabledRepoUnitsGet()))))
}

func paperViewCondition(o SearchRepoOptions) builder.Cond {
	cond := builder.Eq{"r.retracted_unix": 0}.And(PaperUnitEnabled("r.repo_id", unit.TypeCode))
	if o.MinEvidence > 0 {
		cond = cond.And(builder.Eq{"r.evidence_assessed": true}, builder.Gte{"r.evidence_level": o.MinEvidence})
	}
	if o.PaperView == "challenges" {
		issuesReadable := PaperUnitEnabled("r.repo_id", unit.TypeIssues)
		report := builder.Select("1").From("paper_verification").Where(builder.Expr("paper_verification.revision_id = r.id").
			And(builder.Eq{"kind": "attestation"}, builder.In("verdict", "challenged", "falsified"), PaperReportVisible(issuesReadable)))
		open := OpenPaperChallenges("1").And(builder.Expr("issue.repo_id = r.repo_id AND a.commit_id = r.commit_id"))
		cond = cond.And(builder.Or(builder.Exists(report), issuesReadable.And(builder.Exists(open))))
	}
	return builder.In("repository.id", builder.Select("m.repo_id").From("paper_metadata", "m").
		Join("INNER", "paper_revision r", "r.id = m.latest_revision_id").Where(cond))
}
