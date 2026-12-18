// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"errors"
	"html/template"
	"net/http"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	repo_router "github.com/AI4Tuffy/ourfruit/routers/web/repo"
	"github.com/AI4Tuffy/ourfruit/services/context"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

const tplPullPreview templates.TplName = "paper/pull_preview"

type manuscriptPreview struct {
	Revision   *paper_model.Revision
	Label      string
	CommitID   string
	Missing    bool
	TooLarge   bool
	Metadata   paper_service.Metadata
	References []*paper_service.ReadingReference
	BodyHTML   template.HTML
	RawLink    string
	Valid      bool
	Issues     []paper_service.ValidationIssue
	HasErrors  bool
	ErrorCount int
}

type paperPullPreviewData struct {
	ViewMode   string
	Head       *manuscriptPreview
	Base       *manuscriptPreview
	HeadCommit string
	BaseCommit string
	HasPDF     bool
	PDFURL     string
	PDFSource  string
}

func buildManuscriptPreview(ctx *context.Context, commit *git.Commit, revision *paper_model.Revision, label string, validate bool) (*manuscriptPreview, error) {
	if commit == nil {
		return &manuscriptPreview{Label: label, Missing: true}, nil
	}
	sha := commit.ID.String()
	doc := &manuscriptPreview{
		Revision: revision,
		Label:    label,
		CommitID: sha,
		RawLink:  ctx.Repo.RepoLink + "/raw/commit/" + sha + "/" + paper_service.ManuscriptPath,
	}

	var body []byte
	if validate {
		res, err := paper_service.ValidateManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
		if err != nil {
			return nil, err
		}
		doc.Valid = res.Valid
		doc.Issues = res.Issues
		doc.Missing = res.Missing
		doc.TooLarge = res.TooLarge
		doc.Metadata = res.Metadata
		for i := range doc.Issues {
			issue := &doc.Issues[i]
			var key string
			switch issue.Code {
			case "duplicate_reference":
				issue.Message = ctx.Locale.TrString("repo.paper.duplicate_reference", issue.Reference, issue.DuplicateOf)
			case "missing_title":
				key = "repo.paper.preview_missing_title"
			case "missing_authors":
				key = "repo.paper.preview_missing_authors"
			case "missing_abstract":
				key = "repo.paper.preview_missing_abstract"
			case "missing_frontmatter":
				key = "repo.paper.preview_missing_details"
			case "invalid_files":
				key = "repo.paper.invalid_files"
			case "invalid_frontmatter":
				key = "repo.paper.preview_invalid_details"
			}
			if key != "" {
				issue.Message, issue.Target = ctx.Locale.TrString(key), ""
			}
			if issue.Severity == paper_service.ValidationSeverityError {
				doc.HasErrors = true
				doc.ErrorCount++
			}
		}
		body = res.Body
	} else {
		var m *paper_service.Manuscript
		var err error
		if revision != nil {
			snapshot := &paper_service.Snapshot{Commit: commit, Revision: revision}
			m, err = paper_service.ReadSnapshotManuscript(ctx, ctx.Repo.GitRepo, ctx.Repo.Repository.ID, snapshot, setting.UI.MaxDisplayFileSize)
		} else {
			m, err = paper_service.ReadManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
		}
		if errors.Is(err, util.ErrNotExist) {
			doc.Missing = true
			return doc, nil
		}
		if err != nil {
			return nil, err
		}
		doc.TooLarge = m.TooLarge
		doc.Metadata = m.Metadata
		body = m.Body
	}
	if doc.Missing || doc.TooLarge {
		return doc, nil
	}
	var err error
	if revision == nil {
		if err := doc.Metadata.LoadByline(ctx, ctx.Repo.Repository.ID, 0); err != nil {
			return nil, err
		}
	}
	doc.References, err = paper_service.ReadingReferences(ctx, ctx.Doer, ctx.Repo.Repository.ID, revision, doc.Metadata.References)
	if err != nil {
		return nil, err
	}
	if doc.Metadata.BodyFormat == paper_service.BodyFormatLaTeX {
		doc.RawLink = ctx.Repo.RepoLink + "/paper/source/" + sha + "/paper.tex"
	}
	manuscript := &paper_service.Manuscript{Metadata: doc.Metadata, Body: body}
	rendered, err := paper_service.RenderManuscript(ctx, ctx.Repo.Repository, sha, manuscript, nil, doc.References)
	if err != nil {
		return nil, err
	}
	doc.BodyHTML = rendered.HTML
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

	issue, headCommitID, baseCommitID, ok := repo_router.PreparePullPreviewInfo(ctx)
	if !ok {
		return
	}
	if headCommitID == "" {
		ctx.NotFound()
		return
	}

	headCommit, err := ctx.Repo.GitRepo.GetCommit(ctx, headCommitID)
	if err != nil {
		repo_router.HandleGitError(ctx, err)
		return
	}

	var baseCommit *git.Commit
	if baseCommitID != "" {
		if c, err := ctx.Repo.GitRepo.GetCommit(ctx, baseCommitID); err == nil {
			baseCommit = c
		}
	}

	headPDF, err := paper_service.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, headCommit)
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

	headDoc, err := buildManuscriptPreview(ctx, headCommit, nil, ctx.Locale.TrString("repo.paper.preview_proposed"), true)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	var baseDoc *manuscriptPreview
	if viewMode == "base" || viewMode == "compare" {
		baseDoc, err = buildManuscriptPreview(ctx, baseCommit, nil, ctx.Locale.TrString("repo.paper.preview_base"), false)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	if viewMode == "compare" {
		ctx.Data["PaperComparison"], err = renderPaperComparison(ctx, baseDoc, headDoc)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	ctx.Data["HasIssuesOrPullsWritePermission"] = ctx.Repo.Permission.CanWriteIssuesOrPulls(issue.IsPull)
	isPoster := ctx.IsSigned && issue.IsPoster(ctx.Doer.ID)
	ctx.Data["IsIssuePoster"] = isPoster
	if viewMode != "base" && ctx.IsSigned && !isPoster && !issue.IsClosed && !ctx.Repo.Repository.IsArchived && !issue_service.IsLockedForDoer(issue, ctx.Repo.Permission) {
		if err := repo_router.PreparePullReviewForm(ctx, issue, headCommitID); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["CanSubmitReview"] = true
	}
	repo_router.PrepareBranchList(ctx)
	if ctx.Written() {
		return
	}

	data := &paperPullPreviewData{
		ViewMode:   viewMode,
		Head:       headDoc,
		Base:       baseDoc,
		HeadCommit: headCommitID,
		BaseCommit: baseCommitID,
	}
	if headPDF != nil {
		data.HasPDF = true
		data.PDFURL = ctx.Repo.RepoLink + "/paper/pdf/" + headCommitID + "/paper.pdf"
		data.PDFSource = headPDF.Kind
	}
	ctx.Data["PaperPullPreview"] = data
	ctx.HTML(http.StatusOK, tplPullPreview)
}
