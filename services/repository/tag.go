// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"context"
	"fmt"
	"strings"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
	"github.com/AI4Tuffy/ourfruit/modules/repository"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"
)

var ErrPaperRevisionImmutable = util.ErrorWrapTranslatable(util.ErrPermissionDenied, "repo.paper.revision_immutable")

// ErrInvalidTagName represents a "InvalidTagName" kind of error.
type ErrInvalidTagName struct {
	TagName string
}

func (err ErrInvalidTagName) Error() string {
	return fmt.Sprintf("tag name is not valid [tag_name: %s]", err.TagName)
}

func (err ErrInvalidTagName) Unwrap() error {
	return util.ErrInvalidArgument
}

// ErrProtectedTagName represents a "ProtectedTagName" kind of error.
type ErrProtectedTagName struct {
	TagName string
}

// IsErrProtectedTagName checks if an error is a ErrProtectedTagName.
func IsErrProtectedTagName(err error) bool {
	_, ok := err.(ErrProtectedTagName)
	return ok
}

func (err ErrProtectedTagName) Error() string {
	return fmt.Sprintf("tag name is protected [tag_name: %s]", err.TagName)
}

func (err ErrProtectedTagName) Unwrap() error {
	return util.ErrPermissionDenied
}

// ErrTagAlreadyExists represents an error that tag with such name already exists.
type ErrTagAlreadyExists struct {
	TagName string
}

// IsErrTagAlreadyExists checks if an error is an ErrTagAlreadyExists.
func IsErrTagAlreadyExists(err error) bool {
	_, ok := err.(ErrTagAlreadyExists)
	return ok
}

func (err ErrTagAlreadyExists) Error() string {
	return fmt.Sprintf("tag already exists [name: %s]", err.TagName)
}

func (err ErrTagAlreadyExists) Unwrap() error {
	return util.ErrAlreadyExist
}

// CreateNewTag creates a new Git tag directly in the repository.
func CreateNewTag(ctx context.Context, doer *user_model.User, repo *repo_model.Repository, target, tagName, msg string) error {
	if err := repo.MustNotBeArchived(); err != nil {
		return err
	}
	if git.IsTagExist(ctx, repo, tagName) {
		return ErrTagAlreadyExists{TagName: tagName}
	}

	protectedTags, err := git_model.GetProtectedTags(ctx, repo.ID)
	if err != nil {
		return fmt.Errorf("GetProtectedTags: %w", err)
	}
	isAllowed, err := git_model.IsUserAllowedToControlTag(ctx, protectedTags, tagName, doer.ID)
	if err != nil {
		return err
	}
	if !isAllowed {
		return ErrProtectedTagName{TagName: tagName}
	}

	gitRepo, closer, err := git.RepositoryFromContextOrOpen(ctx, repo)
	if err != nil {
		return err
	}
	defer closer.Close()

	commit, err := gitRepo.GetCommit(ctx, util.IfZero(target, repo.DefaultBranch))
	if err != nil {
		return err
	}

	if len(msg) > 0 {
		err = gitRepo.CreateAnnotatedTag(ctx, tagName, msg, commit.ID.String())
	} else {
		err = gitRepo.CreateTag(ctx, tagName, commit.ID.String())
	}
	if err != nil {
		if strings.Contains(err.Error(), "is not a valid tag name") {
			return ErrInvalidTagName{TagName: tagName}
		}
		return err
	}

	objectFormat := git.ObjectFormatFromName(repo.ObjectFormatName)
	commits := repository.NewPushCommits()
	commits.HeadCommit = repository.CommitToPushCommit(commit)
	commits.CompareURL = repo.ComposeCompareURL(objectFormat.EmptyObjectID().String(), commit.ID.String())

	refFullName := git.RefNameFromTag(tagName)
	notify_service.PushCommits(
		ctx, doer, repo,
		&repository.PushUpdateOptions{
			RefFullName: refFullName,
			OldCommitID: objectFormat.EmptyObjectID().String(),
			NewCommitID: commit.ID.String(),
		}, commits)
	notify_service.CreateRef(ctx, doer, repo, refFullName, commit.ID.String())
	return nil
}

// DeleteTagByName deletes a Git tag by name unless it backs a published paper revision or is protected.
func DeleteTagByName(ctx context.Context, repo *repo_model.Repository, tagName string, doer *user_model.User) error {
	if paper_model.IsPaperRevisionTag(tagName) {
		return ErrPaperRevisionImmutable
	}

	gitRepo, closer, err := git.RepositoryFromContextOrOpen(ctx, repo)
	if err != nil {
		return err
	}
	defer closer.Close()

	commitID, err := gitRepo.GetTagCommitID(ctx, tagName)
	if err != nil {
		return err
	}

	protectedTags, err := git_model.GetProtectedTags(ctx, repo.ID)
	if err != nil {
		return fmt.Errorf("GetProtectedTags: %w", err)
	}
	isAllowed, err := git_model.IsUserAllowedToControlTag(ctx, protectedTags, tagName, doer.ID)
	if err != nil {
		return err
	}
	if !isAllowed {
		return ErrProtectedTagName{TagName: tagName}
	}

	if _, _, err := gitcmd.NewCommand("tag", "-d").AddDashesAndList(tagName).WithRepo(repo).RunStdString(ctx); err != nil {
		return fmt.Errorf("git tag -d: %w", err)
	}

	refName := git.RefNameFromTag(tagName)
	objectFormat := git.ObjectFormatFromName(repo.ObjectFormatName)
	notify_service.PushCommits(
		ctx, doer, repo,
		&repository.PushUpdateOptions{
			RefFullName: refName,
			OldCommitID: commitID,
			NewCommitID: objectFormat.EmptyObjectID().String(),
		}, repository.NewPushCommits())
	notify_service.DeleteRef(ctx, doer, repo, refName)
	return nil
}
