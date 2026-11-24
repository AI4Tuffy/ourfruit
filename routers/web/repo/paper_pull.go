// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"html/template"
	"net/http"

	actions_model "github.com/AI4Tuffy/ourfruit/models/actions"
	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/renderhelper"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/base"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/paper"
)

const tplPullPreview templates.TplName = "repo/paper/pull_preview"

type paperPullPreviewDocument struct {
	Label      string
	CommitID   string
	ShortSHA   string
	Missing    bool
	TooLarge   bool
	Metadata   paper.Metadata
	BodyHTML   template.HTML
	RawLink    string
	Valid      bool
	Issues     []paper.ValidationIssue
	HasErrors  bool
	ErrorCount int
}

type paperPullBuildRun struct {
	Index      int64
	WorkflowID string
	Status     string
	Link       string
}

type paperPullPreviewData struct {
	ViewMode   string
	Head       *paperPullPreviewDocument
	Base       *paperPullPreviewDocument
	HeadCommit string
	BaseCommit string
	HasPDF     bool
	PDFURL     string
	PDFSource  string
	BuildRuns  []paperPullBuildRun
}

func buildPullPreviewDoc(ctx *context.Context, commit *git.Commit, label string, validate bool) (*paperPullPreviewDocument, error) {
	if commit == nil {
		return &paperPullPreviewDocument{Label: label, Missing: true}, nil
	}
	sha := commit.ID.String()
	doc := &paperPullPreviewDocument{
		Label:    label,
		CommitID: sha,
		ShortSHA: base.ShortSha(sha),
		RawLink:  ctx.Repo.RepoLink + "/raw/commit/" + sha + "/" + paper.ManuscriptPath,
	}

	if validate {
		res, err := paper.ValidateManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
		if err != nil {
			return nil, err
		}
		doc.Valid = res.Valid
		doc.Issues = res.Issues
		doc.Missing = res.Missing
		doc.TooLarge = res.TooLarge
		doc.Metadata = res.Metadata
		for _, issue := range res.Issues {
			if issue.Severity == paper.ValidationSeverityError {
				doc.HasErrors = true
				doc.ErrorCount++
			}
		}
		if !res.Missing && !res.TooLarge {
			rctx := renderhelper.NewRenderContextRepoFile(ctx, ctx.Repo.Repository, renderhelper.RepoFileOptions{
				CurrentRefSubURL: "commit/" + sha,
			}).WithRelativePath(paper.ManuscriptPath)
			doc.BodyHTML, err = markdown.RenderString(rctx, string(res.Body))
			if err != nil {
				return nil, err
			}
		}
		return doc, nil
	}

	m, err := paper.ReadManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
	if errors.Is(err, util.ErrNotExist) {
		doc.Missing = true
		return doc, nil
	}
	if err != nil {
		return nil, err
	}
	doc.TooLarge = m.TooLarge
	doc.Metadata = m.Metadata
	if !m.TooLarge {
		rctx := renderhelper.NewRenderContextRepoFile(ctx, ctx.Repo.Repository, renderhelper.RepoFileOptions{
			CurrentRefSubURL: "commit/" + sha,
		}).WithRelativePath(paper.ManuscriptPath)
		doc.BodyHTML, err = markdown.RenderString(rctx, string(m.Body))
		if err != nil {
			return nil, err
		}
	}
	return doc, nil
}

// ViewPullPaperPreview renders the manuscript preview and validation status for a pull request.
func ViewPullPaperPreview(ctx *context.Context) {
	if !ctx.Repo.Permission.CanRead(unit.TypeCode) {
		ctx.NotFound()
		return
	}

	ctx.Data["PageIsPullList"] = true
	ctx.Data["PageIsPullPreview"] = true

	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	prViewInfo := newPullRequestViewInfo()
	prViewInfo.prepareViewInfo(ctx, issue)
	if ctx.Written() {
		return
	}

	headCommitID := prViewInfo.CompareInfo.HeadCommitID
	if headCommitID == "" && issue.PullRequest.HasMerged {
		headCommitID = issue.PullRequest.MergedCommitID
	}
	if headCommitID == "" {
		ctx.NotFound()
		return
	}

	headCommit, err := ctx.Repo.GitRepo.GetCommit(ctx, headCommitID)
	if err != nil {
		HandleGitError(ctx, err)
		return
	}

	baseCommitID := util.IfZero(prViewInfo.CompareInfo.CompareBase, GetMergedBaseCommitID(ctx, issue))
	var baseCommit *git.Commit
	if baseCommitID != "" {
		if c, err := ctx.Repo.GitRepo.GetCommit(ctx, baseCommitID); err == nil {
			baseCommit = c
		}
	}

	canReadActions := ctx.Repo.Permission.CanRead(unit.TypeActions)
	headPDF, err := paper.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, headCommit, canReadActions)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.ServerErrorAuto(err)
		return
	}

	viewMode := ctx.FormString("view")
	switch viewMode {
	case "base", "compare":
	case "pdf":
		if headPDF == nil {
			viewMode = "head"
		}
	default:
		viewMode = "head"
	}

	headDoc, err := buildPullPreviewDoc(ctx, headCommit, ctx.Locale.TrString("repo.paper.preview_proposed"), true)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	var baseDoc *paperPullPreviewDocument
	if viewMode == "base" || viewMode == "compare" {
		baseDoc, err = buildPullPreviewDoc(ctx, baseCommit, ctx.Locale.TrString("repo.paper.preview_base"), false)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	var buildRuns []paperPullBuildRun
	if canReadActions && setting.Actions.Enabled && ctx.Repo.Repository.UnitEnabled(ctx, unit.TypeActions) {
		runs, err := db.Find[actions_model.ActionRun](ctx, actions_model.FindRunOptions{
			ListOptions: db.ListOptions{Page: 1, PageSize: 3},
			RepoID:      ctx.Repo.Repository.ID,
			CommitSHA:   headCommitID,
		})
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		buildRuns = make([]paperPullBuildRun, 0, len(runs))
		for _, run := range runs {
			run.Repo = ctx.Repo.Repository
			buildRuns = append(buildRuns, paperPullBuildRun{
				Index:      run.Index,
				WorkflowID: run.WorkflowID,
				Status:     run.Status.String(),
				Link:       run.Link(),
			})
		}
	}

	ctx.Data["HasIssuesOrPullsWritePermission"] = ctx.Repo.Permission.CanWriteIssuesOrPulls(issue.IsPull)
	ctx.Data["IsIssuePoster"] = ctx.IsSigned && issue.IsPoster(ctx.Doer.ID)
	PrepareBranchList(ctx)
	if ctx.Written() {
		return
	}

	data := &paperPullPreviewData{
		ViewMode:   viewMode,
		Head:       headDoc,
		Base:       baseDoc,
		HeadCommit: headCommitID,
		BaseCommit: baseCommitID,
		BuildRuns:  buildRuns,
	}
	if headPDF != nil {
		data.HasPDF = true
		data.PDFURL = ctx.Repo.RepoLink + "/paper/pdf/" + headCommitID + "/paper.pdf"
		data.PDFSource = headPDF.Kind
	}
	ctx.Data["PaperPullPreview"] = data
	ctx.HTML(http.StatusOK, tplPullPreview)
}
