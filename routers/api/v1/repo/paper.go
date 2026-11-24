// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	actions_model "github.com/AI4Tuffy/ourfruit/models/actions"
	"github.com/AI4Tuffy/ourfruit/models/db"
	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/models/renderhelper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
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
	if s.Commit != nil {
		pdfSrc, err := paper.ResolvePaperPDF(ctx, repo, ctx.Repo.GitRepo, s.Commit, ctx.Repo.Permission.CanRead(unit.TypeActions))
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			ctx.APIErrorAuto(err)
			return
		}
		if pdfSrc != nil {
			result.PDFURL = repo.APIURL(ctx) + "/paper/pdf?paper_commit=" + result.Commit
		}
	}
	ctx.JSON(http.StatusOK, result)
}

func resolveAPIPaperSnapshot(ctx *context.APIContext) (*paper.Snapshot, error) {
	sel, err := paper.Select(ctx.Req.URL.Query())
	if err != nil {
		return nil, util.ErrInvalidArgument
	}
	repo := ctx.Repo.Repository
	var head *git.Commit
	if !repo.IsEmpty {
		head, err = ctx.Repo.GitRepo.GetBranchCommit(ctx, repo.DefaultBranch)
		if err != nil {
			return nil, err
		}
	}
	return paper.Resolve(ctx, ctx.Repo.GitRepo, repo.ID, head, ctx.Repo.Permission.CanRead(unit.TypeReleases), sel)
}

func ListPaperRevisions(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/paper/revisions repository repoListPaperRevisions
	// ---
	// summary: List published paper revisions in reverse chronological order
	// produces:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: page, in: query, type: integer, description: Page number starting at 1}
	// - {name: limit, in: query, type: integer, description: Maximum revisions per page}
	// responses:
	//   "200":
	//     "$ref": "#/responses/PaperRevisionList"
	//   "default":
	//     "$ref": "#/responses/error"
	opts := paper.Revisions(ctx.Repo.Repository.ID)
	opts.ListOptions = utils.GetListOptions(ctx)
	releases, total, err := db.FindAndCount[repo_model.Release](ctx, &opts)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	items := make([]api.PaperRevision, 0, len(releases))
	baseVersion := total - int64((opts.Page-1)*opts.PageSize)
	for i, rel := range releases {
		items = append(items, api.PaperRevision{
			ID:          rel.ID,
			Version:     "v" + strconv.FormatInt(baseVersion-int64(i), 10),
			Title:       rel.Title,
			Commit:      rel.Sha1,
			URL:         ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(rel.ID, 10),
			PublishedAt: rel.PublishedUnix.AsTime(),
		})
	}
	ctx.SetLinkHeader(total, opts.PageSize)
	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, items)
}

func GetPaperCitation(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/paper/citation repository repoGetPaperCitation
	// ---
	// summary: Get APA and BibTeX citation metadata for a paper revision or commit
	// produces:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: revision, in: query, type: integer, format: int64, description: Published revision ID}
	// - {name: paper_commit, in: query, type: string, description: Full commit ID}
	// - {name: draft, in: query, type: boolean, description: Read citation for the working draft}
	// responses:
	//   "200":
	//     "$ref": "#/responses/PaperCitation"
	//   "default":
	//     "$ref": "#/responses/error"
	s, err := resolveAPIPaperSnapshot(ctx)
	if errors.Is(err, util.ErrInvalidArgument) {
		ctx.APIError(http.StatusBadRequest, "select one revision, paper_commit or draft")
		return
	}
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	if s.Commit == nil {
		ctx.APIErrorNotFound()
		return
	}
	var version string
	pageURL := ctx.Repo.Repository.HTMLURL(ctx) + "?paper_commit=" + s.Commit.ID.String()
	if s.Revision != nil {
		version, err = paper.RevisionVersion(ctx, ctx.Repo.Repository.ID, s.Revision)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		pageURL = ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(s.Revision.ID, 10)
	}
	cite, err := paper.ResolveCitation(ctx, ctx.Repo.GitRepo, ctx.Repo.Repository, s.Commit, version, pageURL)
	if errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorNotFound()
		return
	}
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.JSON(http.StatusOK, api.PaperCitation{
		FileName: cite.FileName,
		APA:      cite.APA,
		BibTeX:   cite.BibTeX,
		Commit:   s.Commit.ID.String(),
		Version:  version,
		HTMLURL:  pageURL,
	})
}

func GetPaperPDF(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/paper/pdf repository repoGetPaperPDF
	// ---
	// summary: Stream paper.pdf from Git or a matching Actions artifact for the selected paper revision
	// produces:
	// - application/pdf
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: revision, in: query, type: integer, format: int64, description: Published revision ID}
	// - {name: paper_commit, in: query, type: string, description: Full commit ID}
	// - {name: draft, in: query, type: boolean, description: Read PDF for the working draft}
	// - {name: download, in: query, type: boolean, description: Send Content-Disposition attachment header}
	// responses:
	//   "200":
	//     description: Paper PDF stream
	//     schema:
	//       type: file
	//   "default":
	//     "$ref": "#/responses/error"
	s, err := resolveAPIPaperSnapshot(ctx)
	if errors.Is(err, util.ErrInvalidArgument) {
		ctx.APIError(http.StatusBadRequest, "select one revision, paper_commit or draft")
		return
	}
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	if s.Commit == nil {
		ctx.APIErrorNotFound()
		return
	}
	src, err := paper.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, s.Commit, ctx.Repo.Permission.CanRead(unit.TypeActions))
	if errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorNotFound()
		return
	}
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	rc, size, err := paper.OpenPaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, src)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	defer rc.Close()

	disp := httplib.ContentDispositionInline
	if ctx.FormBool("download") {
		disp = httplib.ContentDispositionAttachment
	}
	httplib.ServeSetHeaders(ctx.Resp, httplib.ServeHeaderOptions{
		ContentType:        "application/pdf",
		ContentLength:      &size,
		Filename:           paper.ManuscriptPDFPath,
		ContentDisposition: disp,
		LastModified:       s.Commit.Committer.When,
	})
	if _, err := io.Copy(ctx.Resp, rc); err != nil {
		ctx.APIErrorInternal(err)
	}
}

func GetPaperBuildStatus(ctx *context.APIContext) {
	// swagger:operation GET /repos/{owner}/{repo}/paper/builds repository repoGetPaperBuildStatus
	// ---
	// summary: Query manuscript validation, Actions build runs, and PDF readiness for a commit or pull request
	// produces:
	// - application/json
	// parameters:
	// - {name: owner, in: path, type: string, required: true, description: Account or organization that owns the paper}
	// - {name: repo, in: path, type: string, required: true, description: Repository name of the paper}
	// - {name: pr, in: query, type: integer, format: int64, description: Pull request index}
	// - {name: commit, in: query, type: string, description: Full commit ID}
	// responses:
	//   "200":
	//     "$ref": "#/responses/PaperBuildStatus"
	//   "default":
	//     "$ref": "#/responses/error"
	repo := ctx.Repo.Repository
	commitSHA := ctx.FormTrim("commit")
	pullIndex := ctx.FormInt64("pr")
	if pullIndex < 0 {
		ctx.APIError(http.StatusBadRequest, "invalid pr index")
		return
	}
	if commitSHA == "" && pullIndex > 0 {
		if !ctx.Repo.Permission.CanRead(unit.TypePullRequests) {
			ctx.APIErrorNotFound()
			return
		}
		pr, err := issues_model.GetPullRequestByIndex(ctx, repo.ID, pullIndex)
		if err != nil {
			if issues_model.IsErrPullRequestNotExist(err) {
				ctx.APIErrorNotFound()
			} else {
				ctx.APIErrorInternal(err)
			}
			return
		}
		headID, err := ctx.Repo.GitRepo.GetRefCommitID(ctx, pr.GetGitHeadRefName())
		if errors.Is(err, util.ErrNotExist) && pr.HasMerged && pr.MergedCommitID != "" {
			headID = pr.MergedCommitID
		} else if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		commitSHA = headID
	}
	if commitSHA == "" {
		if repo.IsEmpty {
			ctx.APIErrorNotFound()
			return
		}
		headCommit, err := ctx.Repo.GitRepo.GetBranchCommit(ctx, repo.DefaultBranch)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		commitSHA = headCommit.ID.String()
	}
	if !git.IsStringValidObjectID(git.ObjectFormatFromName(repo.ObjectFormatName), commitSHA) {
		ctx.APIError(http.StatusBadRequest, "invalid commit")
		return
	}
	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, commitSHA)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}

	statuses, err := git_model.GetLatestCommitStatus(ctx, repo.ID, commitSHA, db.ListOptions{})
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	out := api.PaperBuildStatus{
		Commit:    commitSHA,
		PullIndex: pullIndex,
		Runs:      []api.PaperBuildRun{},
	}
	if pullIndex > 0 {
		out.PreviewURL = fmt.Sprintf("%s/pulls/%d/preview", repo.HTMLURL(ctx), pullIndex)
	}
	for _, st := range statuses {
		if st.Context == paper.ManuscriptCheckContext {
			out.ManuscriptState = st.State.String()
			out.ManuscriptDescription = st.Description
			break
		}
	}

	canReadActions := ctx.Repo.Permission.CanRead(unit.TypeActions)
	pdfSrc, err := paper.ResolvePaperPDF(ctx, repo, ctx.Repo.GitRepo, commit, canReadActions)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorAuto(err)
		return
	}
	if pdfSrc != nil {
		out.PDFReady = true
		out.PDFSource = pdfSrc.Kind
		out.PDFURL = repo.APIURL(ctx) + "/paper/pdf?paper_commit=" + commitSHA
	}

	hasPendingRun := false
	hasFailedRun := false
	if canReadActions && setting.Actions.Enabled && repo.UnitEnabled(ctx, unit.TypeActions) {
		runs, err := db.Find[actions_model.ActionRun](ctx, actions_model.FindRunOptions{
			ListOptions: db.ListOptions{Page: 1, PageSize: 10},
			RepoID:      repo.ID,
			CommitSHA:   commitSHA,
		})
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		for _, run := range runs {
			run.Repo = repo
			out.Runs = append(out.Runs, api.PaperBuildRun{
				ID:         run.ID,
				Index:      run.Index,
				WorkflowID: run.WorkflowID,
				Title:      run.Title,
				Status:     run.Status.String(),
				HTMLURL:    run.HTMLURL(ctx),
			})
			switch run.Status {
			case actions_model.StatusFailure, actions_model.StatusCancelled:
				hasFailedRun = true
			case actions_model.StatusWaiting, actions_model.StatusRunning, actions_model.StatusBlocked, actions_model.StatusPending, actions_model.StatusCancelling:
				hasPendingRun = true
			}
		}
	}

	switch {
	case out.ManuscriptState == "failure" || out.ManuscriptState == "error" || hasFailedRun:
		out.OverallState = "failure"
	case hasPendingRun || out.ManuscriptState == "pending" || out.ManuscriptState == "running":
		out.OverallState = "pending"
	case out.ManuscriptState == "success" || out.PDFReady || len(out.Runs) > 0:
		out.OverallState = "success"
	default:
		out.OverallState = "pending"
	}

	ctx.JSON(http.StatusOK, out)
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
	if pdfSrc, err := paper.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, headCommit, ctx.Repo.Permission.CanRead(unit.TypeActions)); err == nil && pdfSrc != nil {
		preview.PDFURL = ctx.Repo.Repository.APIURL(ctx) + "/paper/pdf?paper_commit=" + headCommitID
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
