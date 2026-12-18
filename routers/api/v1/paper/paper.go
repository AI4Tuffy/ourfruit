// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/AI4Tuffy/ourfruit/models/db"
	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/renderhelper"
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
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

func GetPaper(ctx *context.APIContext) {
	sel, err := paper_service.Select(ctx.Req.URL.Query())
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
	s, err := paper_service.Resolve(ctx, ctx.Repo.GitRepo, repo.ID, head, ctx.Repo.Permission.CanRead(unit.TypeCode), sel)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	result := api.PaperSnapshot{References: []api.PaperSource{}, Title: repo.Name, Draft: s.Draft, Materials: []api.PaperMaterial{}, Authors: []string{}}
	result.Lifecycle = paper_service.Lifecycle(s.Revision)
	if s.Commit != nil {
		result.Commit = s.Commit.ID.String()
	}
	if s.Revision != nil {
		counts, err := paper_model.VerificationCounts(ctx, s.Revision, paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer))
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		result.EvidenceLevel = s.Revision.EvidenceLevel
		result.ReportSummary = counts
		result.EvidenceAssessed = s.Revision.EvidenceAssessed
		if s.Revision.RetractedUnix != 0 {
			result.Status = "retracted" // Preserve the withdrawal signal for v1 clients.
			result.RetractedAt = s.Revision.RetractedUnix.AsTimePtr()
		}
		result.RetractionReason = s.Revision.RetractionReason
		result.RevisionID = s.Revision.ID
		result.Version = paper_service.FormatVersion(s.Revision.Version)
	}
	m, err := paper_service.ReadSnapshotManuscript(ctx, ctx.Repo.GitRepo, repo.ID, s, setting.UI.MaxDisplayFileSize)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorAuto(err)
		return
	}
	if m != nil {
		result.MultiFile, result.Keywords, result.Language = m.Metadata.MultiFile, m.Metadata.Keywords, m.Metadata.Language
		result.Title = util.IfZero(m.Metadata.Title, repo.Name)
		result.Authors = append(result.Authors, m.Metadata.Authors...)
		result.Abstract = m.Metadata.Abstract
		refs, err := paper_service.ReadingReferences(ctx, ctx.Doer, repo.ID, s.Revision, m.Metadata.References)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		for _, ref := range refs {
			source := api.PaperSource{DOI: ref.DOI, ArXiv: ref.ArXiv, Version: ref.Version, Relation: string(ref.Relation)}
			if ref.Repo != nil {
				source.Paper = ref.Repo.FullName()
			}
			result.References = append(result.References, source)
		}
		result.BodyFormat = util.IfZero(m.Metadata.BodyFormat, "markdown")
		if m.Metadata.BodyFormat == paper_service.BodyFormatLaTeX {
			result.ManuscriptURL = repo.APIURL(ctx) + "/paper/source?paper_commit=" + result.Commit
		} else {
			result.ManuscriptURL = repo.APIURL(ctx) + "/raw/" + paper_service.ManuscriptPath + "?ref=" + result.Commit
		}
	}
	files, err := paper_service.Materials(ctx, ctx.Repo.GitRepo, s.Commit)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	for _, file := range files {
		result.Materials = append(result.Materials, api.PaperMaterial{
			Path: file.Name(), DownloadURL: repo.APIURL(ctx) + "/raw/" + paper_service.MaterialsDir + "/" + util.PathEscapeSegments(file.Name()) + "?ref=" + result.Commit,
		})
	}
	if s.Commit != nil {
		pdfSrc, err := paper_service.ResolvePaperPDF(ctx, repo, ctx.Repo.GitRepo, s.Commit)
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

func resolveAPIPaperSnapshot(ctx *context.APIContext) (*paper_service.Snapshot, error) {
	sel, err := paper_service.Select(ctx.Req.URL.Query())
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
	return paper_service.Resolve(ctx, ctx.Repo.GitRepo, repo.ID, head, ctx.Repo.Permission.CanRead(unit.TypeCode), sel)
}

func GetLaTeXSource(ctx *context.APIContext) {
	s, err := resolveAPIPaperSnapshot(ctx)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	source, err := paper_service.ReadLaTeXSource(ctx, ctx.Repo.GitRepo, s.Commit)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.ServeContent(bytes.NewReader(source), httplib.ServeHeaderOptions{
		ContentType: "application/x-tex", Filename: "paper.tex",
		ContentDisposition: httplib.ContentDispositionAttachment, LastModified: s.Commit.Committer.When,
	})
}

func ListPaperRevisions(ctx *context.APIContext) {
	opts := paper_service.Revisions(ctx.Repo.Repository.ID)
	opts.ListOptions = utils.GetListOptions(ctx)
	revs, total, err := paper_model.FindPaperRevisions(ctx, &opts)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	items := make([]api.PaperRevision, 0, len(revs))
	for _, rev := range revs {
		items = append(items, api.PaperRevision{
			ID:          rev.ID,
			Version:     paper_service.FormatVersion(rev.Version),
			Title:       rev.Title,
			Commit:      rev.CommitID,
			URL:         ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(rev.ID, 10),
			PublishedAt: rev.PublishedUnix.AsTime(),
		})
	}
	ctx.SetLinkHeader(total, opts.PageSize)
	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, items)
}

func GetPaperCitation(ctx *context.APIContext) {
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
		version = paper_service.FormatVersion(s.Revision.Version)
		pageURL = ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(s.Revision.ID, 10)
	}
	cite, err := paper_service.ResolveCitation(ctx, ctx.Repo.GitRepo, ctx.Repo.Repository, s.Commit, version, pageURL)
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
	src, err := paper_service.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, s.Commit)
	if errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorNotFound()
		return
	}
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	rc, size, err := paper_service.OpenPaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, src)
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
		Filename:           paper_service.ManuscriptPDFPath,
		ContentDisposition: disp,
		LastModified:       s.Commit.Committer.When,
	})
	if _, err := io.Copy(ctx.Resp, rc); err != nil {
		ctx.APIErrorInternal(err)
	}
}

func GetPaperBuildStatus(ctx *context.APIContext) {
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
	}
	if pullIndex > 0 {
		out.PreviewURL = fmt.Sprintf("%s/pulls/%d/preview", repo.HTMLURL(ctx), pullIndex)
	}
	for _, st := range statuses {
		if st.Context == paper_service.ManuscriptCheckContext {
			out.ManuscriptState = st.State.String()
			out.ManuscriptDescription = st.Description
			break
		}
	}

	pdfSrc, err := paper_service.ResolvePaperPDF(ctx, repo, ctx.Repo.GitRepo, commit)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorAuto(err)
		return
	}
	if pdfSrc != nil {
		out.PDFReady = true
		out.PDFSource = pdfSrc.Kind
		out.PDFURL = repo.APIURL(ctx) + "/paper/pdf?paper_commit=" + commitSHA
	}

	switch {
	case out.ManuscriptState == "failure" || out.ManuscriptState == "error":
		out.OverallState = "failure"
	case out.ManuscriptState == "pending" || out.ManuscriptState == "running":
		out.OverallState = "pending"
	case out.ManuscriptState == "success" || out.PDFReady:
		out.OverallState = "success"
	default:
		out.OverallState = "pending"
	}

	ctx.JSON(http.StatusOK, out)
}

func PublishPaperRevision(ctx *context.APIContext) {
	opt := web.GetForm[*api.PublishPaperRevisionOption](ctx)
	rev, err := paper_service.PublishWithRequest(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Doer, *opt)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.JSON(http.StatusOK, api.PaperRevision{
		ID:          rev.ID,
		Version:     paper_service.FormatVersion(rev.Version),
		Title:       rev.Title,
		Commit:      rev.CommitID,
		URL:         ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(rev.ID, 10),
		PublishedAt: rev.PublishedUnix.AsTime(),
	})
}

func GetPullPaperPreview(ctx *context.APIContext) {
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

	res, err := paper_service.ValidateManuscript(ctx, ctx.Repo.GitRepo, headCommit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	if err := res.Metadata.LoadByline(ctx, ctx.Repo.Repository.ID, 0); err != nil {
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
		}).WithRelativePath(paper_service.ManuscriptPath)
		htmlBody, err := markdown.RenderString(rctx, res.Metadata.ReadingMarkdown(string(res.Body)))
		if err != nil {
			ctx.APIErrorInternal(err)
			return
		}
		preview.RenderedHTML = string(htmlBody)
	}
	if pdfSrc, err := paper_service.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, headCommit); err == nil && pdfSrc != nil {
		preview.PDFURL = ctx.Repo.Repository.APIURL(ctx) + "/paper/pdf?paper_commit=" + headCommitID
	}
	ctx.JSON(http.StatusOK, preview)
}

func ListPaperDiscussions(ctx *context.APIContext) {
	opts := paper_service.DiscussionOptions{ListOptions: utils.GetListOptions(ctx), RepoID: ctx.Repo.Repository.ID}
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
	items := convert.ToAPIIssueList(ctx, ctx.Doer, topics)
	if ctx.Repo.Permission.CanRead(unit.TypeCode) {
		if err := paper_service.AttachAnchors(ctx, ctx.Repo.Repository.HTMLURL(ctx), items); err != nil {
			ctx.APIErrorAuto(err)
			return
		}
	}
	ctx.JSON(http.StatusOK, items)
}

func CreatePaperDiscussion(ctx *context.APIContext) {
	opt := web.GetForm[*api.CreateDiscussionOption](ctx)
	topic, err := paper_service.NewDiscussion(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, *opt)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	item := convert.ToAPIIssue(ctx, ctx.Doer, topic)
	if err := paper_service.AttachAnchors(ctx, ctx.Repo.Repository.HTMLURL(ctx), []*api.Issue{item}); err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.JSON(http.StatusCreated, item)
}
