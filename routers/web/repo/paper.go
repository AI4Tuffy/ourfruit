// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/db"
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
	"github.com/AI4Tuffy/ourfruit/modules/web/middleware"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	release_service "github.com/AI4Tuffy/ourfruit/services/release"
)

func CheckPaperRead(ctx *context.Context) {
	context.CheckRepoScopedToken(ctx, auth_model.Read)
}

func CheckPaperWrite(ctx *context.Context) {
	context.CheckRepoScopedToken(ctx, auth_model.Write)
}

func selectedPaper(ctx *context.Context) *paper.Snapshot {
	selection, err := paper.Select(ctx.Req.URL.Query())
	if err != nil {
		ctx.NotFound()
		return nil
	}
	repo := ctx.Repo
	snapshot, err := paper.Resolve(ctx, repo.GitRepo, repo.Repository.ID, repo.Commit, repo.Permission.CanRead(unit.TypeReleases), selection)
	if err != nil {
		HandleGitError(ctx, err)
		return nil
	}
	ctx.Data["PaperDraft"] = snapshot.Draft
	ctx.Data["PaperSnapshot"] = !snapshot.Draft && snapshot.Revision == nil
	if snapshot.Commit != nil {
		ctx.Data["PaperCommit"] = snapshot.Commit.ID.String()
	}
	ctx.Data["PaperAtBranchHead"] = snapshot.Commit == nil || (repo.Commit != nil && snapshot.Commit.ID.String() == repo.Commit.ID.String())
	if snapshot.Revision != nil {
		ctx.Data["PaperRevision"] = snapshot.Revision
		ctx.Data["FirstEditionID"], err = paper.FirstRevisionID(ctx, repo.Repository.ID)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return nil
		}
		ctx.Data["PaperVersion"], err = paper.RevisionVersion(ctx, repo.Repository.ID, snapshot.Revision)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return nil
		}
	}
	return snapshot
}

func PaperHome(ctx *context.Context) {
	if handleRepoHomeFeed(ctx) {
		return
	}
	CheckPaperRead(ctx)
	if ctx.Written() {
		return
	}
	checkHomeCodeViewable(ctx)
	if ctx.Written() {
		return
	}
	ctx.Data["Title"] = ctx.Repo.Repository.Name
	ctx.Data["PageIsPaper"] = true
	if ctx.Repo.Repository.IsBroken() || ctx.Repo.Repository.IsEmpty || ctx.Repo.Commit == nil {
		handleRepoEmptyOrBroken(ctx)
		return
	}
	renderPaper(ctx)
}

func PaperPDF(ctx *context.Context) {
	sha := ctx.PathParam("sha")
	if !git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), sha) {
		ctx.NotFound()
		return
	}
	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, sha)
	if err != nil {
		HandleGitError(ctx, err)
		return
	}
	src, err := paper.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, commit, ctx.Repo.Permission.CanRead(unit.TypeActions))
	if errors.Is(err, util.ErrNotExist) {
		ctx.NotFound()
		return
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	rc, size, err := paper.OpenPaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, src)
	if err != nil {
		HandleGitError(ctx, err)
		return
	}
	defer rc.Close()

	disp := httplib.ContentDispositionInline
	if ctx.FormBool("download") {
		disp = httplib.ContentDispositionAttachment
	}
	repo := ctx.Repo.Repository
	_ = repo.LoadOwner(ctx)
	cachePublic := !repo.IsPrivate && repo.Owner != nil && repo.Owner.Visibility == api.VisibleTypePublic
	ctx.SetServeHeaders(httplib.ServeHeaderOptions{
		ContentType:        "application/pdf",
		ContentLength:      &size,
		Filename:           paper.ManuscriptPDFPath,
		ContentDisposition: disp,
		CacheIsPublic:      cachePublic,
		CacheDuration:      setting.StaticCacheTime,
		LastModified:       commit.Committer.When,
	})
	if _, err := io.Copy(ctx.Resp, rc); err != nil {
		ctx.ServerErrorAuto(err)
	}
}

func renderPaper(ctx *context.Context) {
	snapshot := selectedPaper(ctx)
	if snapshot == nil {
		return
	}
	commit := snapshot.Commit
	prepareCitationFile(ctx, commit)
	if ctx.Written() {
		return
	}
	pdfSrc, err := paper.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, commit, ctx.Repo.Permission.CanRead(unit.TypeActions))
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.ServerErrorAuto(err)
		return
	}
	if pdfSrc != nil {
		pdfURL := ctx.Repo.RepoLink + "/paper/pdf/" + commit.ID.String() + "/paper.pdf"
		isPDFView := ctx.FormString("view") == "pdf"
		toggleQuery := make(url.Values)
		for _, key := range []string{"revision", "paper_commit", "draft"} {
			if v := ctx.Req.URL.Query().Get(key); v != "" {
				toggleQuery.Set(key, v)
			}
		}
		if !isPDFView {
			toggleQuery.Set("view", "pdf")
		}
		toggleURL := ctx.Repo.RepoLink
		if encoded := toggleQuery.Encode(); encoded != "" {
			toggleURL += "?" + encoded
		}
		ctx.Data["PaperHasPDF"] = true
		ctx.Data["PaperPDFURL"] = pdfURL
		ctx.Data["PaperPDFView"] = isPDFView
		ctx.Data["PaperViewToggleURL"] = toggleURL
		ctx.Data["PaperPDFSource"] = pdfSrc.Kind
	}
	manuscript, err := paper.ReadManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
	if errors.Is(err, util.ErrNotExist) {
		ctx.Data["PaperMissing"] = true
	} else if err != nil {
		ctx.ServerErrorAuto(err)
		return
	} else if manuscript.TooLarge {
		ctx.Data["IsFileTooLarge"] = true
	} else {
		ctx.Data["PaperMeta"] = manuscript.Metadata
		if manuscript.Metadata.Title != "" {
			ctx.Data["Title"] = manuscript.Metadata.Title
		}
		rctx := renderhelper.NewRenderContextRepoFile(ctx, ctx.Repo.Repository, renderhelper.RepoFileOptions{
			CurrentRefSubURL: "commit/" + commit.ID.String(),
		}).WithRelativePath(paper.ManuscriptPath)
		ctx.Data["PaperBody"], err = markdown.RenderString(rctx, string(manuscript.Body))
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	ctx.HTML(http.StatusOK, "repo/paper/read")
}

type paperRevisionItem struct {
	Release *repo_model.Release
	Version string
}

func PaperRevisions(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.revisions")
	ctx.Data["PageIsPaperRevisions"] = true
	opts := paper.Revisions(ctx.Repo.Repository.ID)
	opts.Page, opts.PageSize = max(1, ctx.FormInt("page")), setting.UI.IssuePagingNum
	releases, total, err := db.FindAndCount[repo_model.Release](ctx, &opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["FirstEditionID"], err = paper.FirstRevisionID(ctx, ctx.Repo.Repository.ID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if ctx.Repo.Commit != nil && ctx.Repo.Permission.CanWrite(unit.TypeReleases) && !ctx.Repo.Repository.IsArchived {
		ctx.Data["PaperPublishCommit"] = ctx.Repo.Commit.ID.String()
	}
	items := make([]paperRevisionItem, len(releases))
	baseVersion := total - int64((opts.Page-1)*opts.PageSize)
	for i, release := range releases {
		items[i] = paperRevisionItem{
			Release: release,
			Version: "v" + strconv.FormatInt(baseVersion-int64(i), 10),
		}
	}
	ctx.Data["PaperRevisions"] = items
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(opts.PageSize).CurPage(opts.Page).Build()
	ctx.HTML(http.StatusOK, "repo/paper/revisions")
}

func PublishPaperRevision(ctx *context.Context) {
	rel, err := release_service.PublishPaper(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Doer, ctx.FormString("commit"), ctx.FormString("title"))
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "?revision=" + strconv.FormatInt(rel.ID, 10))
}

func PaperDiscussions(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.discussions")
	ctx.Data["PageIsPaperDiscussions"] = true
	ctx.Data["SignInLink"] = middleware.RedirectLinkUserLogin(ctx.Req)
	opts := issue_service.DiscussionOptions{ListOptions: db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}, RepoID: ctx.Repo.Repository.ID}
	topics, total, err := db.FindAndCount[issues_model.Issue](ctx, &opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if err := issues_model.IssueList(topics).LoadPosters(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["PaperTopics"] = topics
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(opts.PageSize).CurPage(opts.Page).Build()
	if sha := ctx.FormString("commit"); ctx.Repo.Permission.CanRead(unit.TypeCode) && git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), sha) {
		section := ctx.FormString("section")
		ctx.Data["DiscussionCommit"] = sha
		ctx.Data["DiscussionSection"] = section
		ctx.Data["DiscussionPassageURL"] = paper.PassageURL(ctx.Repo.RepoLink, sha, section)
	}
	restriction := ctx.Repo.Repository.MustGetUnit(ctx, unit.TypeIssues).IssuesConfig().CreationRestriction
	ctx.Data["CanDiscuss"] = ctx.IsSigned && !ctx.Repo.Repository.IsArchived && issue_service.CheckCreationRestriction(ctx.Repo.Permission, unit.TypeIssues, restriction) == nil
	ctx.HTML(http.StatusOK, "repo/paper/discussions")
}

func CreatePaperDiscussion(ctx *context.Context) {
	form := web.GetForm[*forms.CreateIssueForm](ctx)
	if ctx.HasError() {
		ctx.JSONError(ctx.GetErrMsg())
		return
	}
	topic, err := issue_service.NewDiscussion(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, api.CreateDiscussionOption{
		Title: form.Title, Body: form.Content, Commit: ctx.FormString("commit"), Section: ctx.FormString("section"),
	})
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "/discussions/" + strconv.FormatInt(topic.Index, 10))
}
