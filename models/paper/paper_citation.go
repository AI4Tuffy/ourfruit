// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"cmp"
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

func currentPublicationIDs() *builder.Builder {
	return builder.Select("MAX(id)").From("paper_revision").Where(builder.Eq{"retracted_unix": 0}).GroupBy("repo_id")
}

func currentCitingRevisions() builder.Cond {
	return builder.In("release_id", currentPublicationIDs())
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

// visibleCurrentCitations matches citations made by current revisions where doer can read both papers.
func visibleCurrentCitations(doer *user_model.User) builder.Cond {
	visible := accessibleRepoIDs(doer)
	return builder.In("repo_id", visible).And(builder.In("cited_repo_id", visible), currentCitingRevisions())
}

// FindCitationNeighbors lists up to limit papers outside exclude that cite or are cited by repoIDs, most recently linked first.
func FindCitationNeighbors(ctx context.Context, doer *user_model.User, repoIDs, exclude []int64, limit int) ([]int64, error) {
	type neighbor struct{ RepoID, LastLink int64 }
	var found []neighbor
	for _, side := range [][2]string{{"repo_id", "cited_repo_id"}, {"cited_repo_id", "repo_id"}} {
		err := db.GetEngine(ctx).Table("paper_citation").Select(side[1] + " AS repo_id, MAX(id) AS last_link").
			Where(builder.In(side[0], repoIDs).And(builder.NotIn(side[1], exclude), visibleCurrentCitations(doer))).
			GroupBy(side[1]).OrderBy("last_link DESC").Limit(limit).Find(&found)
		if err != nil {
			return nil, fmt.Errorf("FindCitationNeighbors: %w", err)
		}
	}
	slices.SortFunc(found, func(a, b neighbor) int { return cmp.Compare(b.LastLink, a.LastLink) })
	ids := make([]int64, 0, limit)
	for _, n := range found {
		if len(ids) < limit && !slices.Contains(ids, n.RepoID) {
			ids = append(ids, n.RepoID)
		}
	}
	return ids, nil
}

// FindCitationsAmong lists the citations between the given papers.
func FindCitationsAmong(ctx context.Context, doer *user_model.User, repoIDs []int64) ([]*Citation, error) {
	var rows []*Citation
	err := db.GetEngine(ctx).Where(builder.In("repo_id", repoIDs).And(builder.In("cited_repo_id", repoIDs), visibleCurrentCitations(doer))).Asc("id").Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindCitationsAmong: %w", err)
	}
	return rows, nil
}

// CitedCount is the number of distinct papers citing a paper.
type CitedCount struct {
	CitedRepoID int64
	Count       int64
}

// FindMostCitedPapers ranks papers visible to doer by how many visible papers cite them, ownerID 0 covers all owners and limit 0 lists all.
func FindMostCitedPapers(ctx context.Context, doer *user_model.User, ownerID int64, limit int) ([]*CitedCount, error) {
	visible := accessibleRepoIDs(doer)
	cond := builder.In("repo_id", visible).And(builder.In("cited_repo_id", visible), builder.In("cited_repo_id", publishedPaperIDs()), currentCitingRevisions())
	if ownerID > 0 {
		cond = cond.And(builder.In("cited_repo_id", builder.Select("id").From("repository").Where(builder.Eq{"owner_id": ownerID})))
	}
	sess := db.GetEngine(ctx).Table("paper_citation")
	if limit > 0 {
		sess = sess.Limit(limit)
	}
	var rows []*CitedCount
	err := sess.Select("cited_repo_id, COUNT(DISTINCT repo_id) AS count").
		Where(cond).GroupBy("cited_repo_id").OrderBy("count DESC, cited_repo_id DESC").Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("FindMostCitedPapers: %w", err)
	}
	return rows, nil
}

// CitedPaper is a ranked paper ready for display.
type CitedPaper struct {
	Repo  *repo_model.Repository
	Title string
	Count int64
}

// LoadCitedPapers resolves the repositories and titles of ranked papers, keeping their order.
func LoadCitedPapers(ctx context.Context, rows []*CitedCount) ([]*CitedPaper, error) {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.CitedRepoID)
	}
	repos, err := repo_model.GetRepositoriesMapByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("LoadCitedPapers: %w", err)
	}
	metas, err := GetPaperMetadataByRepoIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("LoadCitedPapers: %w", err)
	}
	papers := make([]*CitedPaper, 0, len(rows))
	for _, row := range rows {
		if repo, meta := repos[row.CitedRepoID], metas[row.CitedRepoID]; repo != nil && meta != nil {
			papers = append(papers, &CitedPaper{Repo: repo, Title: meta.Title, Count: row.Count})
		}
	}
	return papers, nil
}
