// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/globallock"
	"github.com/AI4Tuffy/ourfruit/modules/repository"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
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
	release, err := globallock.Lock(ctx, manuscriptLockKey(repo.ID))
	if err != nil {
		return nil, err
	}
	defer release()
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
	check, err := ValidateManuscript(ctx, gitRepo, head, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return nil, err
	}
	if check.Missing {
		return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.publish_missing")
	}
	if !check.Valid {
		for _, issue := range check.Issues {
			if issue.Code == "duplicate_reference" {
				return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.duplicate_reference", issue.Reference, issue.DuplicateOf)
			}
		}
		return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.publish_invalid")
	}
	authors, err := authorRows(ctx, repo.ID, 0)
	if err != nil {
		return nil, err
	}
	if len(authors) != 0 && !check.Metadata.MultiFile {
		return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.invalid_files")
	}
	if check.Metadata.MultiFile {
		for _, a := range authors {
			if a.Accepted {
				check.Metadata.Authors = append(check.Metadata.Authors, a.Name)
			}
		}
		if len(check.Metadata.Authors) == 0 {
			return nil, util.ErrorWrapTranslatable(util.ErrUnprocessableContent, "repo.paper.authors_unavailable")
		}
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

	rev, err := db.WithTx2(ctx, func(ctx context.Context) (*paper_model.Revision, error) {
		rev, err := paper_model.CreatePaperRevision(ctx, &paper_model.Revision{
			EvidenceAssessed: true,
			EvidenceLevel:    check.EvidenceLevel,
			RepoID:           repo.ID,
			TagName:          tag,
			Title:            title,
			CommitID:         expected,
			PublisherID:      author.ID,
			Publisher:        author,
		})
		if err != nil {
			return nil, err
		}
		if err := freezeAuthors(ctx, rev, authors); err != nil {
			return nil, err
		}
		if err := saveManuscriptSnapshot(ctx, repo.ID, rev.ID, expected, check.Metadata, true); err != nil {
			return nil, err
		}
		if err := indexManuscript(ctx, repo, check.Metadata, rev); err != nil {
			return nil, err
		}
		return rev, nil
	})
	if err != nil {
		return nil, err
	}
	notify_service.NewPaperRevision(ctx, author, repo, rev)
	return rev, nil
}

func PublishWithRequest(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, author *user_model.User, opt api.PublishPaperRevisionOption) (*paper_model.Revision, error) {
	if opt.RequestID == "" {
		return PublishPaper(ctx, repo, gitRepo, author, opt.Commit, opt.Title)
	}
	opt.Title = strings.TrimSpace(opt.Title)
	if utf8.RuneCountInString(opt.RequestID) > 128 || opt.Title == "" || utf8.RuneCountInString(opt.Title) > 255 || !git.IsStringValidObjectID(git.ObjectFormatFromName(repo.ObjectFormatName), opt.Commit) {
		return nil, util.ErrInvalidArgument
	}
	_, err := db.GetEngine(ctx).Exec(`INSERT INTO paper_publish_request (repo_id,user_id,request_key,commit_id,title)
		VALUES (?,?,?,?,?) ON CONFLICT (repo_id,user_id,request_key) DO NOTHING`, repo.ID, author.ID, opt.RequestID, opt.Commit, opt.Title)
	if err != nil {
		return nil, err
	}
	req := paper_model.PublishRequest{RepoID: repo.ID, UserID: author.ID, RequestKey: opt.RequestID}
	has, err := db.GetEngine(ctx).Get(&req)
	if err != nil {
		return nil, err
	}
	if !has || req.CommitID != opt.Commit || req.Title != opt.Title {
		return nil, util.ErrAlreadyExist
	}
	return PublishPaper(ctx, repo, gitRepo, author, req.CommitID, req.Title)
}
