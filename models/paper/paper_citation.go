// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"slices"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"

	"xorm.io/builder"
)

type CitationRelation string

const (
	PaperCitationCites      CitationRelation = "cites"
	PaperCitationExtends    CitationRelation = "extends"
	PaperCitationReplicates CitationRelation = "replicates"
	PaperCitationChallenges CitationRelation = "challenges"
)

// PaperCitationRelations lists the relations in display order.
var PaperCitationRelations = []CitationRelation{PaperCitationExtends, PaperCitationReplicates, PaperCitationChallenges, PaperCitationCites}

func (r CitationRelation) IsValid() bool {
	return slices.Contains(PaperCitationRelations, r)
}

// Citation links a published paper revision to a published revision of another paper on this instance.
type Citation struct {
	ID             int64              `xorm:"pk autoincr"`
	RepoID         int64              `xorm:"INDEX NOT NULL"`
	ReleaseID      int64              `xorm:"UNIQUE(s) NOT NULL"`
	CitedRepoID    int64              `xorm:"INDEX NOT NULL"`
	CitedReleaseID int64              `xorm:"UNIQUE(s) INDEX NOT NULL"`
	Relation       CitationRelation   `xorm:"VARCHAR(20) NOT NULL"`
	CreatedUnix    timeutil.TimeStamp `xorm:"created"`
}

func (Citation) TableName() string { return "paper_citation" }

func init() {
	db.RegisterModel(new(Citation))
}

// ReplacePaperCitations stores the citations of one published revision.
func ReplacePaperCitations(ctx context.Context, releaseID int64, citations []*Citation) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		if _, err := db.GetEngine(ctx).Where("release_id = ?", releaseID).Delete(new(Citation)); err != nil {
			return fmt.Errorf("ReplacePaperCitations: %w", err)
		}
		if len(citations) == 0 {
			return nil
		}
		if _, err := db.GetEngine(ctx).Insert(citations); err != nil {
			return fmt.Errorf("ReplacePaperCitations: %w", err)
		}
		return nil
	})
}

func accessibleRepoIDs(doer *user_model.User) *builder.Builder {
	return builder.Select("id").From("repository").Where(repo_model.AccessibleRepositoryCondition(doer, unit.TypeCode))
}

func currentCitingRevisions() builder.Cond {
	return builder.In("release_id", builder.Select("MAX(id)").From("paper_revision").Where(builder.Eq{"retracted_unix": 0}).GroupBy("repo_id"))
}

// CountPaperCitedBy counts the distinct papers visible to doer that cite repoID.
func CountPaperCitedBy(ctx context.Context, doer *user_model.User, repoID int64) (int64, error) {
	count, err := db.GetEngine(ctx).Where(builder.Eq{"cited_repo_id": repoID}.And(builder.In("repo_id", accessibleRepoIDs(doer)), currentCitingRevisions())).
		Distinct("repo_id").Count(new(Citation))
	if err != nil {
		return 0, fmt.Errorf("CountPaperCitedBy: %w", err)
	}
	return count, nil
}

// FindPaperCitedBy lists citations of repoID made by papers visible to doer, newest first.
func FindPaperCitedBy(ctx context.Context, doer *user_model.User, repoID int64) ([]*Citation, error) {
	var rows []*Citation
	err := db.GetEngine(ctx).Where(builder.Eq{"cited_repo_id": repoID}.And(builder.In("repo_id", accessibleRepoIDs(doer)), currentCitingRevisions())).
		Desc("id").Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindPaperCitedBy: %w", err)
	}
	return rows, nil
}

// FindPaperReferences lists the citations made by one revision to papers visible to doer.
func FindPaperReferences(ctx context.Context, doer *user_model.User, releaseID int64) ([]*Citation, error) {
	rows, _, err := FindPaperReferencesPage(ctx, doer, releaseID, db.ListOptionsAll)
	return rows, err
}

func FindPaperReferencesPage(ctx context.Context, doer *user_model.User, releaseID int64, page db.ListOptions) ([]*Citation, int64, error) {
	rows := make([]*Citation, 0)
	q := db.GetEngine(ctx).Where(builder.Eq{"release_id": releaseID}.And(builder.In("cited_repo_id", accessibleRepoIDs(doer)))).Asc("id")
	if page.IsListAll() {
		err := q.Find(&rows)
		return rows, int64(len(rows)), err
	}
	skip, take := page.GetSkipTake()
	n, err := q.Limit(take, skip).FindAndCount(&rows)
	return rows, n, err
}

// CitedCount is the number of distinct papers citing a paper.
type CitedCount struct {
	CitedRepoID int64
	Count       int64
}

// FindMostCitedPapers ranks papers visible to doer by how many visible papers cite them.
func FindMostCitedPapers(ctx context.Context, doer *user_model.User, limit int) ([]*CitedCount, error) {
	visible := accessibleRepoIDs(doer)
	published := builder.Select("m.repo_id").From("paper_metadata", "m").Join("INNER", "paper_revision r", "r.id = m.latest_revision_id").Where(builder.Eq{"r.retracted_unix": 0})
	var rows []*CitedCount
	err := db.GetEngine(ctx).Table("paper_citation").Select("cited_repo_id, COUNT(DISTINCT repo_id) AS count").
		Where(builder.In("repo_id", visible).And(builder.In("cited_repo_id", visible), builder.In("cited_repo_id", published), currentCitingRevisions())).
		GroupBy("cited_repo_id").OrderBy("count DESC, cited_repo_id DESC").Limit(limit).Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindMostCitedPapers: %w", err)
	}
	return rows, nil
}
