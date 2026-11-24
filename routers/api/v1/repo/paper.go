// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/models/renderhelper"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/utils"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/convert"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	release_service "github.com/AI4Tuffy/ourfruit/services/release"
)

func GetPaper(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/paper repository repoGetPaper
	// ---
	// summary: Read a paper and its supplementary materials at the same revision
	// produces:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: revision, in: query, type: integer, format: int64, description: Published revision ID}
	// - {name: paper_commit, in: query, type: string, description: Full commit ID}
	// - {name: draft, in: query, type: boolean, description: Read the current working manuscript}
	// responses:
	//   "200":
	//     "$ref": "#/responses/PaperSnapshot"
	//   "default":
	//     "$ref": "#/responses/error"
	sel, err := paper.Select(ctx.Req.URL.Query())
	if err != nil {
		ctx.APIError(http.StatusBadRequest, "select one revision, paper_commit or draft")
		return
	}
	repo := ctx.Repo.Repository
	var head *git.Commit
	if !repo.IsEmpty {
		head, err = ctx.Repo.GitRepo.GetBranchCommit(ctx, repo.DefaultBranch)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
	}
	s, err := paper.Resolve(ctx, ctx.Repo.GitRepo, repo.ID, head, ctx.Repo.Permission.CanRead(unit.TypeReleases), sel)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	result := api.PaperSnapshot{Title: repo.Name, Draft: s.Draft, Materials: []api.PaperMaterial{}, Authors: []string{}}
	if s.Commit != nil {
		result.Commit = s.Commit.ID.String()
	}
	if s.Revision != nil {
		result.RevisionID = s.Revision.ID
		result.Version, err = paper.RevisionVersion(ctx, repo.ID, s.Revision)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
	}
	m, err := paper.ReadManuscript(ctx, ctx.Repo.GitRepo, s.Commit, setting.UI.MaxDisplayFileSize)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorAuto(err)
		return
	}
	if m != nil {
		result.Title = util.IfZero(m.Metadata.Title, repo.Name)
		result.Authors = append(result.Authors, m.Metadata.Authors...)
		result.Abstract = m.Metadata.Abstract
		result.ManuscriptURL = repo.APIURL(ctx) + "/raw/" + paper.ManuscriptPath + "?ref=" + result.Commit
	}
	files, err := paper.Materials(ctx, ctx.Repo.GitRepo, s.Commit)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	for _, file := range files {
		result.Materials = append(result.Materials, api.PaperMaterial{
			Path: file.Name(), DownloadURL: repo.APIURL(ctx) + "/media/" + paper.MaterialsDir + "/" + util.PathEscapeSegments(file.Name()) + "?ref=" + result.Commit,
		})
	}
	ctx.JSON(http.StatusOK, result)
}

func PublishPaperRevision(ctx *context.APIContext) {
	// swagger:operation POST /repos/{owner}/{repo}/paper/revisions repository repoPublishPaperRevision
	// ---
	// summary: Publish the reviewed working draft or return its existing published revision
	// consumes:
	// - application/json
	// produces:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - name: body
	//   in: body
	//   required: true
	//   schema: {"$ref": "#/definitions/PublishPaperRevisionOption"}
	// responses:
	//   "200":
	//     "$ref": "#/responses/PaperRevision"
	//   "default":
	//     "$ref": "#/responses/error"
	opt := web.GetForm[*api.PublishPaperRevisionOption](ctx)
	rel, err := release_service.PublishPaper(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Doer, opt.Commit, opt.Title)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	version, err := paper.RevisionVersion(ctx, ctx.Repo.Repository.ID, rel)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.JSON(http.StatusOK, api.PaperRevision{ID: rel.ID, Version: version, Title: rel.Title, Commit: rel.Sha1, URL: ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(rel.ID, 10), PublishedAt: rel.PublishedUnix.AsTime()})
}

func GetPullPaperPreview(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/pulls/{index}/paper-preview repository repoGetPullPaperPreview
	// ---
	// summary: Render and validate a pull request manuscript preview
	// produces:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: index, in: path, type: integer, format: int64, required: true, description: Pull request index}
	// responses:
	//   "200":
	//     "$ref": "#/responses/PaperPullPreview"
	//   "default":
	//     "$ref": "#/responses/error"
	pr, err := issues_model.GetPullRequestByIndex(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("index"))
	if err != nil {
		if issues_model.IsErrPullRequestNotExist(err) {
			ctx.APIErrorNotFound()
		} else {
			ctx.APIErrorInternal(err)
		}
		return
	}

	headCommitID, err := ctx.Repo.GitRepo.GetRefCommitID(ctx, pr.GetGitHeadRefName())
	if errors.Is(err, util.ErrNotExist) {
		if pr.HasMerged && pr.MergedCommitID != "" {
			headCommitID = pr.MergedCommitID
		} else {
			ctx.APIErrorNotFound()
			return
		}
	} else if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	headCommit, err := ctx.Repo.GitRepo.GetCommit(ctx, headCommitID)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}

	baseCommitID := pr.MergeBase
	if !pr.HasMerged {
		if baseCommit, err := ctx.Repo.GitRepo.GetBranchCommit(ctx, pr.BaseBranch); err == nil {
			baseCommitID = baseCommit.ID.String()
		}
	}

	res, err := paper.ValidateManuscript(ctx, ctx.Repo.GitRepo, headCommit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	preview := api.PaperPullPreview{
		Valid:      res.Valid,
		Missing:    res.Missing,
		TooLarge:   res.TooLarge,
		BaseCommit: baseCommitID,
		HeadCommit: headCommitID,
		Title:      util.IfZero(res.Metadata.Title, ctx.Repo.Repository.Name),
		Authors:    append([]string{}, res.Metadata.Authors...),
		Abstract:   res.Metadata.Abstract,
		Issues:     make([]api.PaperValidationIssue, 0, len(res.Issues)),
	}
	for _, issue := range res.Issues {
		preview.Issues = append(preview.Issues, api.PaperValidationIssue{
			Code:     issue.Code,
			Severity: string(issue.Severity),
			Message:  issue.Message,
			Target:   issue.Target,
		})
	}
	if !res.Missing && !res.TooLarge {
		rctx := renderhelper.NewRenderContextRepoFile(ctx, ctx.Repo.Repository, renderhelper.RepoFileOptions{
			CurrentRefSubURL: "commit/" + headCommitID,
		}).WithRelativePath(paper.ManuscriptPath)
		htmlBody, err := markdown.RenderString(rctx, string(res.Body))
		if err != nil {
			ctx.APIErrorInternal(err)
			return
		}
		preview.RenderedHTML = string(htmlBody)
	}
	ctx.JSON(http.StatusOK, preview)
}

func ListPaperDiscussions(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/discussions issue repoListPaperDiscussions
	// ---
	// summary: List open and closed paper discussions in order of last activity
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: page, in: query, type: integer, description: Page number starting at 1}
	// - {name: limit, in: query, type: integer, description: Maximum discussions per page}
	// responses:
	//   "200":
	//     "$ref": "#/responses/IssueList"
	//   "default":
	//     "$ref": "#/responses/error"
	opts := issue_service.DiscussionOptions{ListOptions: utils.GetListOptions(ctx), RepoID: ctx.Repo.Repository.ID}
	topics, total, err := db.FindAndCount[issues_model.Issue](ctx, &opts)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	if err := issues_model.IssueList(topics).LoadAttributes(ctx); err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.SetLinkHeader(total, opts.PageSize)
	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, convert.ToAPIIssueList(ctx, ctx.Doer, topics))
}

func CreatePaperDiscussion(ctx *context.APIContext) {
	// swagger:operation POST /repos/{owner}/{repo}/discussions issue repoCreatePaperDiscussion
	// ---
	// summary: Start a paper discussion
	// consumes:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - name: body
	//   in: body
	//   required: true
	//   schema: {"$ref": "#/definitions/CreateDiscussionOption"}
	// responses:
	//   "201":
	//     "$ref": "#/responses/Issue"
	//   "default":
	//     "$ref": "#/responses/error"
	opt := web.GetForm[*api.CreateDiscussionOption](ctx)
	topic, err := issue_service.NewDiscussion(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, *opt)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.JSON(http.StatusCreated, convert.ToAPIIssue(ctx, ctx.Doer, topic))
}
