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
	"github.com/AI4Tuffy/ourfruit/modules/globallock"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

func manuscriptLockKey(repoID int64) string {
	return fmt.Sprintf("paper_manuscript_%d", repoID)
}

// SyncPaperMetadata saves the working draft and indexes the most recent publication when present.
func SyncPaperMetadata(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository) error {
	if repo == nil || repo.ID <= 0 {
		return nil
	}
	return globallock.LockAndDo(ctx, manuscriptLockKey(repo.ID), func(ctx context.Context) error {
		return syncPaperMetadata(ctx, repo, gitRepo)
	})
}

func syncPaperMetadata(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository) error {
	if gitRepo == nil && !repo.IsEmpty {
		opened, closer, err := git.RepositoryFromContextOrOpen(ctx, repo)
		if err != nil {
			return fmt.Errorf("syncPaperMetadata: %w", err)
		}
		defer closer.Close()
		gitRepo = opened
	}

	var draft, published *Manuscript
	var draftCommit string
	if !repo.IsEmpty {
		head, err := gitRepo.GetBranchCommit(ctx, repo.DefaultBranch)
		if err == nil {
			draftCommit = head.ID.String()
			draft, err = ReadManuscript(ctx, gitRepo, head, setting.UI.MaxDisplayFileSize)
		}
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			return err
		}
	}

	rev, err := paper_model.GetLatestPaperRevision(ctx, repo.ID)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		return err
	}
	if draft != nil {
		if err := draft.Metadata.LoadByline(ctx, repo.ID, 0); err != nil {
			return err
		}
	}
	var indexed bool
	if rev != nil {
		indexed, err = db.GetEngine(ctx).Table("paper_manuscript").
			Join("INNER", "paper_metadata", "paper_metadata.repo_id = paper_manuscript.repo_id AND paper_metadata.latest_revision_id = paper_manuscript.revision_id").
			Where("paper_manuscript.repo_id = ? AND paper_manuscript.revision_id = ? AND paper_manuscript.commit_id = ?", repo.ID, rev.ID, rev.CommitID).
			And("paper_metadata.latest_published_unix = ?", rev.PublishedUnix).Exist()
		if err != nil {
			return err
		}
	}
	if rev != nil && !repo.IsEmpty && !indexed {
		if rev.CommitID == draftCommit && draft != nil {
			published = new(*draft)
		} else {
			published, err = readRevisionManuscript(ctx, gitRepo, rev)
			if err != nil && !errors.Is(err, util.ErrNotExist) {
				return err
			}
		}
	}

	return db.WithTx(ctx, func(ctx context.Context) error {
		if draft == nil {
			if err := paper_model.DeleteDraftManuscript(ctx, repo.ID); err != nil {
				return err
			}
		} else if err := saveManuscriptSnapshot(ctx, repo.ID, 0, draftCommit, draft.Metadata, false); err != nil {
			return err
		}

		if indexed {
			return nil
		}
		if published != nil {
			if err := published.Metadata.LoadByline(ctx, repo.ID, rev.ID); err != nil {
				return err
			}
			if err := saveManuscriptSnapshot(ctx, repo.ID, rev.ID, rev.CommitID, published.Metadata, false); err != nil {
				return err
			}
			return indexManuscript(ctx, repo, published.Metadata, rev)
		}
		if draft != nil {
			return indexManuscript(ctx, repo, draft.Metadata, nil)
		}
		return paper_model.DeletePaperMetadataByRepoID(ctx, repo.ID)
	})
}

func readRevisionManuscript(ctx context.Context, gitRepo *git.Repository, rev *paper_model.Revision) (*Manuscript, error) {
	commit, err := gitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return nil, err
	}
	return ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
}

func indexManuscript(ctx context.Context, repo *repo_model.Repository, meta Metadata, rev *paper_model.Revision) error {
	var latestRevisionID int64
	var latestPublished, firstPublished timeutil.TimeStamp
	if rev != nil {
		latestRevisionID = rev.ID
		latestPublished = rev.PublishedUnix
		var err error
		if firstPublished, err = paper_model.GetFirstPublishedUnix(ctx, repo.ID); err != nil {
			return err
		}
	}

	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = repo.Name
	}
	if utf8.RuneCountInString(title) > 255 {
		runes := []rune(title)
		title = string(runes[:255])
	}

	authors := make([]string, 0, len(meta.Authors))
	for _, a := range meta.Authors {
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
		Abstract:            strings.TrimSpace(meta.Abstract),
		LatestRevisionID:    latestRevisionID,
		LatestPublishedUnix: latestPublished,
		FirstPublishedUnix:  firstPublished,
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
