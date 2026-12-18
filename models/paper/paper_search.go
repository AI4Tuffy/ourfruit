// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"

	"xorm.io/builder"
)

// TrendingWindow is how far back activity counts towards trending papers.
const TrendingWindow = 30 * 24 * time.Hour

// SuggestedPaper is a published paper offered below a search box.
type SuggestedPaper struct {
	Repo     *repo_model.Repository
	Metadata *Metadata
}

func loadSuggestedPapers(ctx context.Context, repoIDs []int64) ([]*SuggestedPaper, error) {
	repos, err := repo_model.GetRepositoriesMapByIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	metas, err := GetPaperMetadataByRepoIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	papers := make([]*SuggestedPaper, 0, len(repoIDs))
	for _, id := range repoIDs {
		if repo, meta := repos[id], metas[id]; repo != nil && meta != nil {
			papers = append(papers, &SuggestedPaper{Repo: repo, Metadata: meta})
		}
	}
	return papers, nil
}

func publishedPaperIDs() *builder.Builder {
	return builder.Select("m.repo_id").From("paper_metadata", "m").Join("INNER", "paper_revision r", "r.id = m.latest_revision_id").Where(builder.Eq{"r.retracted_unix": 0})
}

// findTrendingPaperIDs ranks public papers by how many readers other than the owner recently starred, discussed or verified them,
// plus how many public papers recently cited them. Each reader counts once per paper.
func findTrendingPaperIDs(ctx context.Context, limit int) ([]int64, error) {
	since := timeutil.TimeStampNow().AddDuration(-TrendingWindow)
	recent := builder.Gte{"created_unix": since}
	var signals []string
	var args []any
	for _, signal := range []*builder.Builder{
		builder.Select("repo_id, uid AS actor").From("star").Where(recent),
		builder.Select("repo_id, poster_id AS actor").From("issue").Where(recent),
		builder.Select("issue.repo_id, comment.poster_id AS actor").From("comment").Join("INNER", "issue", "issue.id = comment.issue_id").
			Where(builder.Eq{"comment.type": 0}.And(builder.Gte{"comment.created_unix": since})), // 0 is a plain comment
		builder.Select("repo_id, user_id AS actor").From("paper_verification").Where(builder.Gte{"updated_unix": since}),
		builder.Select("cited_repo_id AS repo_id, -repo_id AS actor").From("paper_citation"). // negative, so papers never collide with users
													Where(recent.And(builder.In("repo_id", accessibleRepoIDs(nil)), currentCitingRevisions())),
	} {
		sql, signalArgs, err := signal.ToSQL()
		if err != nil {
			return nil, fmt.Errorf("findTrendingPaperIDs: %w", err)
		}
		signals, args = append(signals, sql), append(args, signalArgs...)
	}
	// SQLite rejects the parentheses builder.Union puts around each part
	sql, filterArgs, err := builder.Select("s.repo_id").From("("+strings.Join(signals, " UNION ")+") s").Join("INNER", "repository", "repository.id = s.repo_id").
		Where(builder.Expr("s.actor <> repository.owner_id").And(builder.In("s.repo_id", accessibleRepoIDs(nil)), builder.In("s.repo_id", publishedPaperIDs()))).
		GroupBy("s.repo_id").OrderBy("COUNT(*) DESC, s.repo_id DESC").ToSQL()
	if err != nil {
		return nil, fmt.Errorf("findTrendingPaperIDs: %w", err)
	}
	var ids []int64
	if err := db.GetEngine(ctx).SQL(fmt.Sprintf("%s LIMIT %d", sql, limit), append(args, filterArgs...)...).Find(&ids); err != nil {
		return nil, fmt.Errorf("findTrendingPaperIDs: %w", err)
	}
	return ids, nil
}

// FindTrendingPapers loads the papers with the most recent activity.
func FindTrendingPapers(ctx context.Context, limit int) ([]*SuggestedPaper, error) {
	ids, err := findTrendingPaperIDs(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("FindTrendingPapers: %w", err)
	}
	papers, err := loadSuggestedPapers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("FindTrendingPapers: %w", err)
	}
	return papers, nil
}

// TrendingOrder puts the trending papers first when searching repositories, empty without any recent activity.
func TrendingOrder(ctx context.Context) (db.SearchOrderBy, error) {
	ids, err := findTrendingPaperIDs(ctx, 50)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	var order strings.Builder
	order.WriteString("CASE repository.id")
	for rank, id := range ids {
		fmt.Fprintf(&order, " WHEN %d THEN %d", id, rank)
	}
	fmt.Fprintf(&order, " ELSE %d END", len(ids))
	return db.SearchOrderBy(order.String()), nil
}

// SuggestPapers completes keyword to published papers visible to doer by title or author, titles starting with it first.
func SuggestPapers(ctx context.Context, doer *user_model.User, keyword string, limit int) ([]*SuggestedPaper, error) {
	keyword = strings.ToLower(keyword)
	var metas []*Metadata
	err := db.GetEngine(ctx).Where(builder.In("repo_id", publishedPaperIDs()).And(builder.In("repo_id", accessibleRepoIDs(doer)),
		builder.Or(builder.Like{"lower_title", keyword}, builder.Like{"lower_authors", keyword}))).
		OrderBy("CASE WHEN lower_title LIKE ? THEN 0 WHEN lower_title LIKE ? THEN 1 ELSE 2 END, first_published_unix DESC, repo_id DESC", keyword+"%", "%"+keyword+"%").
		Limit(limit).Cols("repo_id").Find(&metas)
	if err != nil {
		return nil, fmt.Errorf("SuggestPapers: %w", err)
	}
	ids := make([]int64, 0, len(metas))
	for _, meta := range metas {
		ids = append(ids, meta.RepoID)
	}
	papers, err := loadSuggestedPapers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("SuggestPapers: %w", err)
	}
	return papers, nil
}
