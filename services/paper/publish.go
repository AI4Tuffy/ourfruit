// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	release_service "github.com/AI4Tuffy/ourfruit/services/release"
)

// PublishPaper publishes the reviewed default-branch commit or returns its existing revision.
func PublishPaper(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, author *user_model.User, expected, title string) (*repo_model.Release, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 255 || !git.IsStringValidObjectID(git.ObjectFormatFromName(repo.ObjectFormatName), expected) {
		return nil, util.ErrInvalidArgument
	}
	tag := RevisionTagPrefix + expected
	// A revision release whose registration was interrupted gets registered on retry instead of failing on its existing tag.
	findPublished := func() (*repo_model.Release, bool, error) {
		rel, err := repo_model.GetRelease(ctx, repo.ID, tag)
		if repo_model.IsErrReleaseNotExist(err) || err == nil && !IsPaperRevision(rel) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if rel.Sha1 != expected {
			return nil, false, util.ErrAlreadyExist
		}
		_, err = paper_model.GetPaperRevisionByReleaseID(ctx, rel.ID)
		if !errors.Is(err, util.ErrNotExist) {
			return rel, err == nil, err
		}
		rel.Repo = repo
		return rel, true, registerPaperRevision(ctx, gitRepo, rel)
	}
	if published, found, err := findPublished(); err != nil || found {
		return published, err
	}
	if repo.IsEmpty {
		return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.publish_missing")
	}
	head, err := gitRepo.GetBranchCommit(ctx, repo.DefaultBranch)
	if err != nil {
		return nil, err
	}
	if head.ID.String() != expected {
		return nil, util.ErrorWrapTranslatable(util.ErrAlreadyExist, "repo.paper.publish_stale")
	}
	_, err = ManuscriptEntry(ctx, gitRepo, head)
	if errors.Is(err, util.ErrNotExist) {
		return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.publish_missing")
	}
	if err != nil {
		return nil, err
	}
	if git.IsTagExist(ctx, repo, tag) {
		target, err := gitRepo.GetTagCommit(ctx, tag)
		if err != nil {
			return nil, err
		}
		if target.ID.String() != expected {
			return nil, util.ErrAlreadyExist
		}
	}
	rel := &repo_model.Release{Repo: repo, RepoID: repo.ID, Publisher: author, PublisherID: author.ID, TagName: tag, Target: expected, Title: title}
	if err := release_service.CreateRelease(ctx, gitRepo, rel, nil, "", ""); err != nil {
		if published, found, lookupErr := findPublished(); lookupErr == nil && found {
			return published, nil
		}
		return nil, err
	}
	return rel, registerPaperRevision(ctx, gitRepo, rel)
}

func registerPaperRevision(ctx context.Context, gitRepo *git.Repository, rel *repo_model.Release) error {
	if _, err := paper_model.AddPaperRevision(ctx, rel); err != nil {
		return err
	}
	if err := IndexRevisionCitations(ctx, rel.Repo, gitRepo, rel); err != nil {
		return err
	}
	return SyncPaperMetadata(ctx, rel.Repo, gitRepo)
}
