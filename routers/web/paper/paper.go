// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/modules/web/middleware"
	repo_router "github.com/AI4Tuffy/ourfruit/routers/web/repo"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

func CheckPaperRead(ctx *context.Context) {
	context.CheckRepoScopedToken(ctx, auth_model.Read)
}

func CheckPaperWrite(ctx *context.Context) {
	context.CheckRepoScopedToken(ctx, auth_model.Write)
}

func selectedPaper(ctx *context.Context) *paper_service.Snapshot {
	selection, err := paper_service.Select(ctx.Req.URL.Query())
	if err != nil {
		ctx.NotFound()
		return nil
	}
	repo := ctx.Repo
	snapshot, err := paper_service.Resolve(ctx, repo.GitRepo, repo.Repository.ID, repo.Commit, repo.Permission.CanRead(unit.TypeCode), selection)
	if err != nil {
		repo_router.HandleGitError(ctx, err)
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
		ctx.Data["FirstEditionID"], err = paper_service.FirstRevisionID(ctx, repo.Repository.ID)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return nil
		}
		ctx.Data["PaperVersion"] = paper_service.FormatVersion(snapshot.Revision.Version)
	}
	return snapshot
}

func Home(ctx *context.Context) {
	CheckPaperRead(ctx)
	if ctx.Written() {
		return
	}
	repo_router.CheckHomeCodeViewable(ctx)
	if ctx.Written() {
		return
	}
	ctx.Data["Title"] = ctx.Repo.Repository.Name
	ctx.Data["PageIsPaper"] = true
	if ctx.Repo.Repository.IsBroken() || ctx.Repo.Repository.IsEmpty || ctx.Repo.Commit == nil {
		repo_router.HandleRepoEmptyOrBroken(ctx)
		return
	}
	renderPaper(ctx)
}

func PDF(ctx *context.Context) {
	sha := ctx.PathParam("sha")
	if !git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), sha) {
		ctx.NotFound()
		return
	}
	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, sha)
	if err != nil {
		repo_router.HandleGitError(ctx, err)
		return
	}
	src, err := paper_service.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, commit)
	if errors.Is(err, util.ErrNotExist) {
		ctx.NotFound()
		return
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	rc, size, err := paper_service.OpenPaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, src)
	if err != nil {
		repo_router.HandleGitError(ctx, err)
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
		Filename:           paper_service.ManuscriptPDFPath,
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
	if rev := snapshot.Revision; rev != nil {
		counts, err := paper_model.VerificationCounts(ctx, rev, ctx.Repo.Permission.CanRead(unit.TypeIssues))
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["Status"] = paper_service.Status(rev, counts)
	}
	if ctx.IsSigned {
		mark := paper_model.Bookmark{UserID: ctx.Doer.ID, RepoID: ctx.Repo.Repository.ID}
		has, err := db.GetEngine(ctx).Get(&mark)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		if has {
			if rev := snapshot.Revision; rev != nil && rev.Version > mark.LastReadVersion {
				if _, err := db.GetEngine(ctx).ID(mark.ID).Where("last_read_version < ?", rev.Version).Cols("last_read_version").Update(&paper_model.Bookmark{LastReadVersion: rev.Version}); err != nil {
					ctx.ServerErrorAuto(err)
					return
				}
				mark.LastReadVersion = rev.Version
			}
			ctx.Data["Bookmark"] = &mark
		}
	}
	preparePaperVersionMenu(ctx)
	if ctx.Written() {
		return
	}
	version := ""
	pageURL := ctx.Repo.Repository.HTMLURL(ctx) + "?paper_commit=" + commit.ID.String()
	if rev := snapshot.Revision; rev != nil {
		version = paper_service.FormatVersion(rev.Version)
		pageURL = ctx.Repo.Repository.HTMLURL(ctx) + "?revision=" + strconv.FormatInt(rev.ID, 10)
	}
	cite, err := paper_service.ResolveCitation(ctx, ctx.Repo.GitRepo, ctx.Repo.Repository, commit, version, pageURL)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.ServerErrorAuto(err)
		return
	}
	if cite != nil {
		ctx.Data["CitationFileName"] = cite.FileName
		ctx.Data["CitationAPA"] = cite.APA
		ctx.Data["CitationBibTeX"] = cite.BibTeX
	}
	pdfSrc, err := paper_service.ResolvePaperPDF(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, commit)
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
	manuscript, err := paper_service.ReadManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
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
		var counts map[string]int64
		if ctx.Repo.Permission.CanRead(unit.TypeIssues) {
			counts, err = paper_model.DiscussionCounts(ctx, ctx.Repo.Repository.ID, commit.ID.String())
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
		rendered, err := paper_service.RenderManuscript(ctx, ctx.Repo.Repository, commit.ID.String(), manuscript.Body, counts)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["PaperBody"] = rendered.HTML
		ctx.Data["PaperTOC"] = newPaperTOC(rendered.Headings)
	}
	ctx.HTML(http.StatusOK, "paper/read")
}

type paperTOCItem struct {
	Fragment string
	Text     string
	Depth    int
}

// newPaperTOC is rendered server-side so the contents sidebar does not shift the page in after load
func newPaperTOC(headings []*markup.TocHeadingItem) []paperTOCItem {
	if len(headings) == 0 {
		return nil
	}
	minLevel := headings[0].HeadingLevel
	for _, h := range headings {
		minLevel = min(minLevel, h.HeadingLevel)
	}
	items := make([]paperTOCItem, len(headings))
	for i, h := range headings {
		items[i] = paperTOCItem{
			Fragment: strings.TrimPrefix(h.AnchorID, "user-content-"),
			Text:     h.InnerText,
			Depth:    min(3, h.HeadingLevel-minLevel),
		}
	}
	return items
}

type paperRevisionItem struct {
	Revision *paper_model.Revision
	Version  string
	Latest   bool
}

func newPaperRevisionItems(revs []*paper_model.Revision, total int64) []paperRevisionItem {
	items := make([]paperRevisionItem, len(revs))
	for i, rev := range revs {
		items[i] = paperRevisionItem{
			Revision: rev,
			Version:  paper_service.FormatVersion(rev.Version),
			Latest:   rev.Version == int(total),
		}
	}
	return items
}

const paperVersionMenuSize = 10

// preparePaperVersionMenu loads the newest revisions for the version selector on the reading page
func preparePaperVersionMenu(ctx *context.Context) {
	if !ctx.Repo.Permission.CanRead(unit.TypeCode) {
		return
	}
	opts := paper_service.Revisions(ctx.Repo.Repository.ID)
	opts.Page, opts.PageSize = 1, paperVersionMenuSize
	revs, total, err := paper_model.FindPaperRevisions(ctx, &opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["PaperVersionMenu"] = newPaperRevisionItems(revs, total)
	ctx.Data["PaperVersionMenuMore"] = total > int64(len(revs))
}

func Revisions(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.revisions")
	ctx.Data["PageIsPaperRevisions"] = true
	opts := paper_service.Revisions(ctx.Repo.Repository.ID)
	opts.Page, opts.PageSize = max(1, ctx.FormInt("page")), setting.UI.IssuePagingNum
	revs, total, err := paper_model.FindPaperRevisions(ctx, &opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["FirstEditionID"], err = paper_service.FirstRevisionID(ctx, ctx.Repo.Repository.ID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if ctx.Repo.Commit != nil && ctx.Repo.Permission.CanWrite(unit.TypeCode) && !ctx.Repo.Repository.IsArchived {
		ctx.Data["PaperPublishCommit"] = ctx.Repo.Commit.ID.String()
	}
	if err := paper_model.LoadPublishers(ctx, revs); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["PaperRevisions"] = newPaperRevisionItems(revs, total)
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(opts.PageSize).CurPage(opts.Page).Build()
	ctx.HTML(http.StatusOK, "paper/revisions")
}

func PublishPaperRevision(ctx *context.Context) {
	rev, err := paper_service.PublishPaper(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Doer, ctx.FormString("commit"), ctx.FormString("title"))
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "?revision=" + strconv.FormatInt(rev.ID, 10))
}

func Discussions(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.discussions")
	ctx.Data["PageIsPaperDiscussions"] = true
	ctx.Data["SignInLink"] = middleware.RedirectLinkUserLogin(ctx.Req)
	opts := paper_service.DiscussionOptions{ListOptions: db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}, RepoID: ctx.Repo.Repository.ID}
	topics, total, err := db.FindAndCount[issues_model.Issue](ctx, &opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if err := issues_model.IssueList(topics).LoadPosters(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if len(topics) > 0 && ctx.Repo.Permission.CanRead(unit.TypeCode) {
		ids := make([]int64, len(topics))
		for i, t := range topics {
			ids[i] = t.ID
		}
		anchors := map[int64]paper_model.DiscussionAnchor{}
		if err := db.GetEngine(ctx).In("issue_id", ids).Find(&anchors); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["PaperAnchors"] = anchors
	}
	ctx.Data["PaperTopics"] = topics
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(opts.PageSize).CurPage(opts.Page).Build()
	if sha := ctx.FormString("commit"); ctx.Repo.Permission.CanRead(unit.TypeCode) && git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), sha) {
		section := ctx.FormString("section")
		ctx.Data["DiscussionCommit"] = sha
		ctx.Data["DiscussionSection"] = section
		ctx.Data["DiscussionPassageURL"] = paper_service.PassageURL(ctx.Repo.RepoLink, sha, section)
	}
	restriction := ctx.Repo.Repository.MustGetUnit(ctx, unit.TypeIssues).IssuesConfig().CreationRestriction
	ctx.Data["CanDiscuss"] = ctx.IsSigned && !ctx.Repo.Repository.IsArchived && issue_service.CheckCreationRestriction(ctx.Repo.Permission, unit.TypeIssues, restriction) == nil
	ctx.HTML(http.StatusOK, "paper/discussions")
}

func CreatePaperDiscussion(ctx *context.Context) {
	form := web.GetForm[*forms.CreateIssueForm](ctx)
	if ctx.HasError() {
		ctx.JSONError(ctx.GetErrMsg())
		return
	}
	topic, err := paper_service.NewDiscussion(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, api.CreateDiscussionOption{
		TopicType: ctx.FormString("topic_type"), OriginalText: ctx.FormString("original_text"), SuggestedText: ctx.FormString("suggested_text"), Title: form.Title, Body: form.Content, Commit: ctx.FormString("commit"), Section: ctx.FormString("section"),
	})
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "/discussions/" + strconv.FormatInt(topic.Index, 10))
}
