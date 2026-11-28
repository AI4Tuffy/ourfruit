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

	opts := Revisions(repo.ID)
	opts.PageSize = 1
	releases, err := db.Find[repo_model.Release](ctx, &opts)
	if err != nil {
		return fmt.Errorf("SyncPaperMetadata: %w", err)
	}
	if len(releases) > 0 {
		rel := releases[0]
		if commit, err := gitRepo.GetCommit(ctx, rel.Sha1); err == nil {
			if m, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize); err == nil {
				manuscript = m
				latestRevisionID = rel.ID
				latestPublished = rel.PublishedUnix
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
