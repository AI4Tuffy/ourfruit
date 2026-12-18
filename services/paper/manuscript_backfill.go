// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/globallock"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

func manuscriptsToBackfill(ctx context.Context, after int64) ([]int64, error) {
	var ids []int64
	err := db.GetEngine(ctx).SQL(`SELECT r.id FROM repository r
		LEFT JOIN paper_manuscript d ON d.repo_id = r.id AND d.revision_id = 0
		LEFT JOIN branch b ON b.repo_id = r.id AND b.name = r.default_branch AND NOT b.is_deleted
		WHERE r.id > ? AND r.status = ? AND (
			(r.is_empty AND d.id IS NOT NULL)
			OR (NOT r.is_empty AND (d.id IS NULL OR d.title = '' OR b.id IS NULL OR b.commit_id <> d.commit_id))
			OR EXISTS (SELECT 1 FROM paper_revision v
				LEFT JOIN paper_manuscript m ON m.repo_id = v.repo_id AND m.revision_id = v.id
				WHERE v.repo_id = r.id AND m.id IS NULL))
		ORDER BY r.id LIMIT 50`, after, repo_model.RepositoryReady).Find(&ids)
	return ids, err
}

// BackfillManuscripts imports missing publication snapshots and refreshes stale working drafts.
func BackfillManuscripts(ctx context.Context) {
	var cursor int64
	for ctx.Err() == nil {
		ids, err := manuscriptsToBackfill(ctx, cursor)
		if err != nil {
			log.Error("Listing papers for metadata import: %v", err)
			return
		}
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			cursor = id
			err := globallock.LockAndDo(ctx, manuscriptLockKey(id), func(ctx context.Context) error {
				repo, err := repo_model.GetRepositoryByID(ctx, id)
				if err != nil {
					return err
				}
				if repo.IsEmpty {
					return syncPaperMetadata(ctx, repo, nil)
				}
				gitRepo, closer, err := git.RepositoryFromContextOrOpen(ctx, repo)
				if err != nil {
					return err
				}
				defer closer.Close()
				return backfillRepository(ctx, repo, gitRepo)
			})
			if err != nil && !repo_model.IsErrRepoNotExist(err) {
				log.Warn("Importing manuscript metadata for repository %d: %v", id, err)
			}
		}
	}
}

func backfillRepository(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository) error {
	// The default branch can move while a batch is queued.
	head, err := gitRepo.GetBranchCommitID(ctx, repo.DefaultBranch)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		return err
	}
	current, err := db.GetEngine(ctx).Where("repo_id = ? AND revision_id = 0 AND commit_id = ? AND title <> ''", repo.ID, head).Exist(new(paper_model.Manuscript))
	if err != nil {
		return err
	}
	if !current {
		if err := syncPaperMetadata(ctx, repo, gitRepo); err != nil {
			return err
		}
	}

	var cursor int64
	for ctx.Err() == nil {
		var rows []paper_model.Revision
		err := db.GetEngine(ctx).Table("paper_revision").Select("paper_revision.*").
			Join("LEFT", "paper_manuscript", "paper_manuscript.repo_id = paper_revision.repo_id AND paper_manuscript.revision_id = paper_revision.id").
			Where("paper_revision.repo_id = ? AND paper_revision.id > ? AND paper_manuscript.id IS NULL", repo.ID, cursor).
			Asc("paper_revision.id").Limit(50).Find(&rows)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, rev := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			cursor = rev.ID
			m, err := readRevisionManuscript(ctx, gitRepo, &rev)
			if errors.Is(err, util.ErrNotExist) {
				continue
			}
			if err == nil {
				err = saveManuscriptSnapshot(ctx, repo.ID, rev.ID, rev.CommitID, m.Metadata, false)
			}
			if err != nil {
				log.Warn("Importing manuscript metadata for revision %d: %v", rev.ID, err)
			}
		}
	}
	return ctx.Err()
}
