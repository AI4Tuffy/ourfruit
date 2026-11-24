// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package release

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"xorm.io/builder"
)

// PublishPaper publishes the reviewed default-branch commit or returns its existing revision.
func PublishPaper(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, author *user_model.User, expected, title string) (*repo_model.Release, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 255 || !git.IsStringValidObjectID(git.ObjectFormatFromName(repo.ObjectFormatName), expected) {
		return nil, util.ErrInvalidArgument
	}
	findPublished := func() (*repo_model.Release, bool, error) {
		var rel repo_model.Release
		found, err := db.GetEngine(ctx).Where(paper.Revisions(repo.ID).ToConds().And(builder.Eq{"sha1": expected})).Asc("published_unix", "id").Get(&rel)
		if err != nil || !found {
			return nil, false, err
		}
		return &rel, true, nil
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
	_, err = paper.ManuscriptEntry(ctx, gitRepo, head)
	if errors.Is(err, util.ErrNotExist) {
		return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.publish_missing")
	}
	if err != nil {
		return nil, err
	}
	tag := paper.RevisionTagPrefix + expected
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
	if err := CreateRelease(ctx, gitRepo, rel, nil, "", ""); err != nil {
		if published, found, lookupErr := findPublished(); lookupErr == nil && found {
			return published, nil
		}
		return nil, err
	}
	return rel, nil
}
