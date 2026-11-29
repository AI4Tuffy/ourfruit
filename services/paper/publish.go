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
	"github.com/AI4Tuffy/ourfruit/modules/repository"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"
)

// PublishPaper publishes the reviewed default-branch commit or returns its existing revision.
func PublishPaper(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, author *user_model.User, expected, title string) (*paper_model.Revision, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 255 || !git.IsStringValidObjectID(git.ObjectFormatFromName(repo.ObjectFormatName), expected) {
		return nil, util.ErrInvalidArgument
	}
	if err := repo.MustNotBeArchived(); err != nil {
		return nil, err
	}
	tag := RevisionTagPrefix + expected
	findPublished := func() (*paper_model.Revision, bool, error) {
		rev, err := paper_model.GetPaperRevisionByTag(ctx, repo.ID, tag)
		if errors.Is(err, util.ErrNotExist) {
			rev, err = paper_model.GetPaperRevisionByCommit(ctx, repo.ID, expected)
		}
		if errors.Is(err, util.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if rev.CommitID != expected {
			return nil, false, util.ErrAlreadyExist
		}
		return rev, true, nil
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
	} else {
		if err := gitRepo.CreateTag(ctx, tag, expected); err != nil {
			return nil, err
		}
		objectFormat := git.ObjectFormatFromName(repo.ObjectFormatName)
		commits := repository.NewPushCommits()
		commits.HeadCommit = repository.CommitToPushCommit(head)
		commits.CompareURL = repo.ComposeCompareURL(objectFormat.EmptyObjectID().String(), head.ID.String())
		refFullName := git.RefNameFromTag(tag)
		notify_service.PushCommits(
			ctx, author, repo,
			&repository.PushUpdateOptions{
				RefFullName: refFullName,
				OldCommitID: objectFormat.EmptyObjectID().String(),
				NewCommitID: head.ID.String(),
			}, commits)
		notify_service.CreateRef(ctx, author, repo, refFullName, head.ID.String())
	}

	rev, err := paper_model.CreatePaperRevision(ctx, &paper_model.Revision{
		RepoID:      repo.ID,
		TagName:     tag,
		Title:       title,
		CommitID:    expected,
		PublisherID: author.ID,
		Publisher:   author,
	})
	if err != nil {
		return nil, err
	}
	notify_service.NewPaperRevision(ctx, author, repo, rev)
	if err := IndexRevisionCitations(ctx, repo, gitRepo, rev); err != nil {
		return nil, err
	}
	if err := SyncPaperMetadata(ctx, repo, gitRepo); err != nil {
		return nil, err
	}
	return rev, nil
}
