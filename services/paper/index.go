// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

// SyncPaperMetadata extracts paper.md metadata into paper_metadata for search and explore.
func SyncPaperMetadata(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository) error {
	if repo == nil || repo.ID <= 0 {
		return nil
	}
	if repo.IsEmpty {
		return paper_model.DeletePaperMetadataByRepoID(ctx, repo.ID)
	}

	if gitRepo == nil {
		opened, closer, err := git.RepositoryFromContextOrOpen(ctx, repo)
		if err != nil {
			return fmt.Errorf("SyncPaperMetadata: %w", err)
		}
		defer closer.Close()
		gitRepo = opened
	}

	var (
		manuscript       *Manuscript
		latestRevisionID int64
		latestPublished  timeutil.TimeStamp
	)

	rev, err := paper_model.GetLatestPaperRevision(ctx, repo.ID)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		return fmt.Errorf("SyncPaperMetadata: %w", err)
	}
	if err == nil {
		if commit, err := gitRepo.GetCommit(ctx, rev.CommitID); err == nil {
			if m, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize); err == nil {
				manuscript = m
				latestRevisionID = rev.ID
				latestPublished = rev.PublishedUnix
			} else if !errors.Is(err, util.ErrNotExist) {
				return fmt.Errorf("SyncPaperMetadata: %w", err)
			}
		}
	}

	if manuscript == nil {
		commit, err := gitRepo.GetBranchCommit(ctx, repo.DefaultBranch)
		if errors.Is(err, util.ErrNotExist) {
			return paper_model.DeletePaperMetadataByRepoID(ctx, repo.ID)
		}
		if err != nil {
			return fmt.Errorf("SyncPaperMetadata: %w", err)
		}
		m, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
		if errors.Is(err, util.ErrNotExist) {
			return paper_model.DeletePaperMetadataByRepoID(ctx, repo.ID)
		}
		if err != nil {
			return fmt.Errorf("SyncPaperMetadata: %w", err)
		}
		manuscript = m
	}

	title := strings.TrimSpace(manuscript.Metadata.Title)
	if title == "" {
		title = repo.Name
	}
	if utf8.RuneCountInString(title) > 255 {
		runes := []rune(title)
		title = string(runes[:255])
	}

	authors := make([]string, 0, len(manuscript.Metadata.Authors))
	for _, a := range manuscript.Metadata.Authors {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			authors = append(authors, trimmed)
		}
	}

	return paper_model.UpsertPaperMetadata(ctx, &paper_model.Metadata{
		RepoID:              repo.ID,
		Title:               title,
		LowerTitle:          strings.ToLower(title),
		Authors:             authors,
		LowerAuthors:        strings.ToLower(strings.Join(authors, "\n")),
		Abstract:            strings.TrimSpace(manuscript.Metadata.Abstract),
		LatestRevisionID:    latestRevisionID,
		LatestPublishedUnix: latestPublished,
	})
}

func BackfillEvidence(ctx context.Context) {
	var cursor int64
	for ctx.Err() == nil {
		var rows []paper_model.Revision
		if err := db.GetEngine(ctx).Where("id > ? AND evidence_assessed = ?", cursor, false).Asc("id").Limit(50).Find(&rows); err != nil {
			log.Error("Reading unassessed paper revisions: %v", err)
			return
		}
		if len(rows) == 0 {
			return
		}
		for _, rev := range rows {
			if ctx.Err() != nil {
				return
			}
			cursor = rev.ID
			if err := assessRevision(ctx, &rev); err != nil {
				log.Warn("Assessing paper revision %d: %v", rev.ID, err)
			}
		}
	}
}

func assessRevision(ctx context.Context, rev *paper_model.Revision) error {
	repo, err := repo_model.GetRepositoryByID(ctx, rev.RepoID)
	if err != nil {
		return err
	}
	gitRepo, closer, err := git.RepositoryFromContextOrOpen(ctx, repo)
	if err != nil {
		return err
	}
	defer closer.Close()
	commit, err := gitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return err
	}
	check, err := ValidateManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return err
	}
	_, err = db.GetEngine(ctx).ID(rev.ID).Where("evidence_assessed = ?", false).Cols("evidence_assessed", "evidence_level").Update(&paper_model.Revision{EvidenceAssessed: true, EvidenceLevel: check.EvidenceLevel})
	return err
}
