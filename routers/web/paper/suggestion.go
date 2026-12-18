// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	web_context "github.com/AI4Tuffy/ourfruit/services/context"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
	pull_service "github.com/AI4Tuffy/ourfruit/services/pull"
	files_service "github.com/AI4Tuffy/ourfruit/services/repository/files"
)

func discussionAnchor(ctx *web_context.Context) (*issues_model.Issue, *paper_model.DiscussionAnchor, error) {
	issue, err := issues_model.GetIssueByIndex(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("index"))
	if err != nil {
		return nil, nil, err
	}
	anchor := &paper_model.DiscussionAnchor{IssueID: issue.ID}
	has, err := db.GetEngine(ctx).Get(anchor)
	if err != nil {
		return nil, nil, err
	}
	if !has || issue.IsPull {
		return nil, nil, util.ErrNotExist
	}
	return issue, anchor, nil
}

func Suggest(ctx *web_context.Context) {
	issue, _, err := discussionAnchor(ctx)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	if issue_service.IsLockedForDoer(issue, ctx.Repo.Permission) {
		ctx.JSONErrorAuto(util.ErrPermissionDenied)
		return
	}
	edit := &paper_model.SuggestedEdit{IssueID: issue.ID, UserID: ctx.Doer.ID, OriginalText: ctx.FormString("original_text"), SuggestedText: ctx.FormString("suggested_text")}
	if strings.TrimSpace(edit.OriginalText) == "" || edit.OriginalText == edit.SuggestedText {
		ctx.JSONErrorAuto(util.ErrInvalidArgument)
		return
	}
	err = db.WithTx(ctx, func(tx context.Context) error {
		comment, err := issue_service.CreateIssueComment(tx, ctx.Doer, ctx.Repo.Repository, issue, ctx.Locale.TrString("repo.paper.suggested_edit"), nil)
		if err != nil {
			return err
		}
		edit.CommentID = comment.ID
		return db.Insert(tx, edit)
	})
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/discussions/%d#issuecomment-%d", ctx.Repo.RepoLink, issue.Index, edit.CommentID))
}

func ApplySuggestion(ctx *web_context.Context) {
	issue, anchor, err := discussionAnchor(ctx)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	edit := &paper_model.SuggestedEdit{}
	has, err := db.GetEngine(ctx).Where("id = ? AND issue_id = ?", ctx.PathParamInt64("edit"), issue.ID).
		And("comment_id = 0 OR comment_id IN (SELECT id FROM comment WHERE issue_id = ?)", issue.ID).Get(edit)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	if !has {
		ctx.JSONErrorAuto(util.ErrNotExist)
		return
	}
	if edit.AppliedCommit == "" {
		if err := applyEdit(ctx, issue, anchor, edit); err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "?paper_commit=" + edit.AppliedCommit)
}

func applyEdit(ctx *web_context.Context, issue *issues_model.Issue, anchor *paper_model.DiscussionAnchor, edit *paper_model.SuggestedEdit) error {
	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, anchor.CommitID)
	if err != nil {
		return err
	}
	entry, err := paper_service.ManuscriptEntry(ctx, ctx.Repo.GitRepo, commit)
	if err != nil {
		return err
	}
	blob := entry.Blob(ctx.Repo.GitRepo)
	if blob.Size(ctx) >= setting.UI.MaxDisplayFileSize {
		return util.ErrUnprocessableContent
	}
	text, err := blob.GetBlobContent(ctx, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return err
	}
	if strings.Count(text, edit.OriginalText) != 1 {
		return util.ErrAlreadyExist
	}
	updated := strings.Replace(text, edit.OriginalText, edit.SuggestedText, 1)
	out, err := files_service.ChangeRepoFiles(ctx, ctx.Repo.Repository, ctx.Doer, &files_service.ChangeRepoFilesOptions{
		Message: fmt.Sprintf("Apply manuscript suggestion #%d from discussion #%d (user %d)", edit.ID, issue.Index, edit.UserID),
		Files:   []*files_service.ChangeRepoFile{{Operation: "update", TreePath: paper_service.ManuscriptPath, SHA: entry.ID.String(), ContentReader: strings.NewReader(updated)}},
	})
	if pull_service.IsErrSHADoesNotMatch(err) {
		return util.ErrAlreadyExist
	}
	if files_service.IsErrUserCannotCommit(err) || pull_service.IsErrFilePathProtected(err) {
		return util.ErrPermissionDenied
	}

	if err != nil {
		return err
	}
	edit.AppliedCommit = out.Commit.SHA
	_, err = db.GetEngine(ctx).ID(edit.ID).Cols("applied_commit").Update(edit)
	return err
}

func ResolveChallenge(ctx *web_context.Context) {
	issue, anchor, err := discussionAnchor(ctx)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	if anchor.TopicType != "challenge" {
		ctx.JSONErrorAuto(util.ErrInvalidArgument)
		return
	}
	rev, err := paper_model.GetPaperRevisionByVersion(ctx, ctx.Repo.Repository.ID, ctx.FormInt("version"))
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	target, err := ctx.Repo.GitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	source, err := ctx.Repo.GitRepo.GetCommit(ctx, anchor.CommitID)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ok, err := target.HasPreviousCommit(ctx, ctx.Repo.GitRepo, source.ID)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	if !ok || rev.RetractedUnix != 0 {
		ctx.JSONErrorAuto(util.ErrInvalidArgument)
		return
	}
	anchor.ResolvedRevisionID = rev.ID
	if _, err := db.GetEngine(ctx).ID(issue.ID).Cols("resolved_revision_id").Update(anchor); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/discussions/%d", ctx.Repo.RepoLink, issue.Index))
}
