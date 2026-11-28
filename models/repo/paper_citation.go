// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"context"
	"fmt"
	"slices"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"

	"xorm.io/builder"
)

type PaperCitationRelation string

const (
	PaperCitationCites      PaperCitationRelation = "cites"
	PaperCitationExtends    PaperCitationRelation = "extends"
	PaperCitationReplicates PaperCitationRelation = "replicates"
	PaperCitationChallenges PaperCitationRelation = "challenges"
)

// PaperCitationRelations lists the relations in display order.
var PaperCitationRelations = []PaperCitationRelation{PaperCitationExtends, PaperCitationReplicates, PaperCitationChallenges, PaperCitationCites}

func (r PaperCitationRelation) IsValid() bool {
	return slices.Contains(PaperCitationRelations, r)
}

// PaperCitation links a published paper revision to a published revision of another paper on this instance.
type PaperCitation struct {
	ID             int64                 `xorm:"pk autoincr"`
	RepoID         int64                 `xorm:"INDEX NOT NULL"`
	ReleaseID      int64                 `xorm:"UNIQUE(s) NOT NULL"`
	CitedRepoID    int64                 `xorm:"INDEX NOT NULL"`
	CitedReleaseID int64                 `xorm:"UNIQUE(s) INDEX NOT NULL"`
	Relation       PaperCitationRelation `xorm:"VARCHAR(20) NOT NULL"`
	CreatedUnix    timeutil.TimeStamp    `xorm:"created"`
}

func init() {
	db.RegisterModel(new(PaperCitation))
}

// ReplacePaperCitations stores the citations of one published revision.
func ReplacePaperCitations(ctx context.Context, releaseID int64, citations []*PaperCitation) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		if _, err := db.GetEngine(ctx).Where("release_id = ?", releaseID).Delete(new(PaperCitation)); err != nil {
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

// DeletePaperCitationsByReleaseID removes the citations made by or pointing to a revision.
func DeletePaperCitationsByReleaseID(ctx context.Context, releaseID int64) error {
	_, err := db.GetEngine(ctx).Where(builder.Eq{"release_id": releaseID}.Or(builder.Eq{"cited_release_id": releaseID})).Delete(new(PaperCitation))
	if err != nil {
		return fmt.Errorf("DeletePaperCitationsByReleaseID: %w", err)
	}
	return nil
}

func accessibleRepoIDs(doer *user_model.User) *builder.Builder {
	return builder.Select("id").From("repository").Where(AccessibleRepositoryCondition(doer, unit.TypeCode))
}

// CountPaperCitedBy counts the distinct papers visible to doer that cite repoID.
func CountPaperCitedBy(ctx context.Context, doer *user_model.User, repoID int64) (int64, error) {
	count, err := db.GetEngine(ctx).Where(builder.Eq{"cited_repo_id": repoID}.And(builder.In("repo_id", accessibleRepoIDs(doer)))).
		Distinct("repo_id").Count(new(PaperCitation))
	if err != nil {
		return 0, fmt.Errorf("CountPaperCitedBy: %w", err)
	}
	return count, nil
}

// FindPaperCitedBy lists citations of repoID made by papers visible to doer, newest first.
func FindPaperCitedBy(ctx context.Context, doer *user_model.User, repoID int64) ([]*PaperCitation, error) {
	var rows []*PaperCitation
	err := db.GetEngine(ctx).Where(builder.Eq{"cited_repo_id": repoID}.And(builder.In("repo_id", accessibleRepoIDs(doer)))).
		Desc("id").Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindPaperCitedBy: %w", err)
	}
	return rows, nil
}

// FindPaperReferences lists the citations made by one revision to papers visible to doer.
func FindPaperReferences(ctx context.Context, doer *user_model.User, releaseID int64) ([]*PaperCitation, error) {
	var rows []*PaperCitation
	err := db.GetEngine(ctx).Where(builder.Eq{"release_id": releaseID}.And(builder.In("cited_repo_id", accessibleRepoIDs(doer)))).
		Asc("id").Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindPaperReferences: %w", err)
	}
	return rows, nil
}

// PaperCitedCount is the number of distinct papers citing a paper.
type PaperCitedCount struct {
	CitedRepoID int64
	Count       int64
}

// FindMostCitedPapers ranks papers visible to doer by how many visible papers cite them.
func FindMostCitedPapers(ctx context.Context, doer *user_model.User, limit int) ([]*PaperCitedCount, error) {
	visible := accessibleRepoIDs(doer)
	var rows []*PaperCitedCount
	err := db.GetEngine(ctx).Table("paper_citation").Select("cited_repo_id, COUNT(DISTINCT repo_id) AS count").
		Where(builder.In("repo_id", visible).And(builder.In("cited_repo_id", visible))).
		GroupBy("cited_repo_id").OrderBy("count DESC, cited_repo_id DESC").Limit(limit).Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindMostCitedPapers: %w", err)
	}
	return rows, nil
}
