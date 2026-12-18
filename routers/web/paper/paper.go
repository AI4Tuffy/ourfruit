// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"bytes"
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
	repo_router "github.com/AI4Tuffy/ourfruit/routers/web/repo"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"

	"xorm.io/builder"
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
	ctx.Data["CanDiscuss"] = repo_router.CanStartDiscussion(ctx)
	ctx.Data["PaperSnapshot"] = !snapshot.Draft && snapshot.Revision == nil
	if snapshot.Commit != nil {
		ctx.Data["PaperCommit"] = snapshot.Commit.ID.String()
	}
	ctx.Data["PaperAtBranchHead"] = snapshot.Commit == nil || (repo.Commit != nil && snapshot.Commit.ID.String() == repo.Commit.ID.String())
	if snapshot.Revision != nil || (snapshot.Draft && repo.Permission.CanWrite(unit.TypeCode)) {
		ctx.Data["FirstEditionID"], err = paper_service.FirstRevisionID(ctx, repo.Repository.ID)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return nil
		}
	}
	if snapshot.Revision != nil {
		ctx.Data["PaperRevision"] = snapshot.Revision
		ctx.Data["PaperVersion"] = snapshot.Revision.Version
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

func LaTeXSource(ctx *context.Context) {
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
	source, err := paper_service.ReadLaTeXSource(ctx, ctx.Repo.GitRepo, commit)
	if errors.Is(err, util.ErrNotExist) {
		ctx.NotFound()
		return
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.ServeContent(bytes.NewReader(source), httplib.ServeHeaderOptions{
		ContentType: "application/x-tex", Filename: "paper.tex",
		ContentDisposition: httplib.ContentDispositionAttachment, LastModified: commit.Committer.When,
	})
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
		counts, err := paper_model.VerificationCounts(ctx, rev, paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer))
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["ReportSummary"] = counts
		if _, err := prepareSignalActions(ctx, rev, counts); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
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
	version := ""
	pageURL := ctx.Repo.Repository.HTMLURL(ctx) + "?paper_commit=" + commit.ID.String()
	if rev := snapshot.Revision; rev != nil {
		version = rev.PublishedUnix.AsTime().Format("2006-01-02")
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
	}
	manuscript, err := paper_service.ReadSnapshotManuscript(ctx, ctx.Repo.GitRepo, ctx.Repo.Repository.ID, snapshot, setting.UI.MaxDisplayFileSize)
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
		var refs []*paper_service.ReadingReference
		if ctx.Data["PaperPDFView"] != true {
			refs, err = paper_service.ReadingReferences(ctx, ctx.Doer, ctx.Repo.Repository.ID, snapshot.Revision, manuscript.Metadata.References)
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
		ctx.Data["PaperReferences"] = refs
		var counts map[string]int64
		if ctx.Repo.Permission.CanRead(unit.TypeIssues) {
			counts, err = paper_model.DiscussionCounts(ctx, ctx.Repo.Repository.ID, commit.ID.String())
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
		rendered, err := paper_service.RenderManuscript(ctx, ctx.Repo.Repository, commit.ID.String(), manuscript, counts, refs)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["PaperBody"] = rendered.HTML
		ctx.Data["PaperEmptyDraft"] = snapshot.Draft && rendered.HTML == "" && ctx.Data["PaperPDFView"] != true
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
	Revision        *paper_model.Revision
	PreviousVersion int
	Latest          bool
}

func newPaperRevisionItems(revs []*paper_model.Revision, total int64) []paperRevisionItem {
	items := make([]paperRevisionItem, len(revs))
	for i, rev := range revs {
		items[i] = paperRevisionItem{
			Revision:        rev,
			PreviousVersion: rev.Version - 1,
			Latest:          rev.Version == int(total),
		}
	}
	return items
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
	if ctx.Repo.Commit != nil && ctx.Repo.Permission.CanWrite(unit.TypeCode) && ctx.Repo.Repository.CanContentChange() {
		head := ctx.Repo.Commit.ID.String()
		_, err := paper_model.GetPaperRevisionByCommit(ctx, ctx.Repo.Repository.ID, head)
		if errors.Is(err, util.ErrNotExist) {
			ctx.Data["PaperPublishCommit"] = head
		} else if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	if err := paper_model.LoadPublishers(ctx, revs); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	revisionIDs := make([]int64, len(revs))
	for i, rev := range revs {
		revisionIDs[i] = rev.ID
	}
	summaries, err := paper_model.ReportSummaries(ctx, revisionIDs, builder.Expr("?", paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer)))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["PaperReportSummaries"] = summaries
	ctx.Data["PaperRevisions"] = newPaperRevisionItems(revs, total)
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(opts.PageSize).CurPage(opts.Page).Build()
	ctx.HTML(http.StatusOK, "paper/revisions")
}

func CompareRevisions(ctx *context.Context) {
	from, to := ctx.FormInt("from"), ctx.FormInt("to")
	if from < 1 || to <= from {
		ctx.NotFound()
		return
	}
	var previews []*manuscriptPreview
	for _, version := range []int{from, to} {
		rev, err := paper_model.GetPaperRevisionByVersion(ctx, ctx.Repo.Repository.ID, version)
		if errors.Is(err, util.ErrNotExist) {
			ctx.NotFound()
			return
		}
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		commit, err := ctx.Repo.GitRepo.GetCommit(ctx, rev.CommitID)
		if err != nil {
			repo_router.HandleGitError(ctx, err)
			return
		}
		doc, err := buildManuscriptPreview(ctx, commit, rev, util.Iif(version == from, "original", "revised"), false)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		previews = append(previews, doc)
	}
	comparison, err := renderPaperComparison(ctx, previews[0], previews[1])
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Title"] = ctx.Tr("repo.paper.preview_compare")
	ctx.Data["PageIsPaperRevisions"] = true
	ctx.Data["PaperComparison"] = comparison
	ctx.HTML(http.StatusOK, "paper/compare")
}

func PublishPaperRevision(ctx *context.Context) {
	rev, err := paper_service.PublishPaper(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Doer, ctx.FormString("commit"), ctx.FormString("title"))
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "?revision=" + strconv.FormatInt(rev.ID, 10))
}

type discussionLink struct {
	paper_model.DiscussionAnchor `xorm:"extends"`
	PublishedUnix                int64
	PassageURL                   string `xorm:"-"`
}

func Discussions(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.discussions")
	ctx.Data["PageIsPaperDiscussions"] = true
	opts := paper_service.DiscussionOptions{ListOptions: db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}, RepoID: ctx.Repo.Repository.ID}
	canFilter := ctx.Repo.Permission.CanRead(unit.TypeCode) && paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer)
	ctx.Data["CanFilterPaperDiscussions"] = canFilter
	if ctx.FormBool("open_challenges") {
		sha := ctx.FormString("commit")
		if !canFilter || !git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), sha) {
			ctx.NotFound()
			return
		}
		opts.OpenChallengeCommit = sha
		ctx.Data["ShowOpenChallenges"] = true
	} else if view := ctx.FormString("view"); view == "challenges" || view == "suggestions" {
		if !canFilter {
			ctx.NotFound()
			return
		}
		opts.View = view
		ctx.Data["DiscussionView"] = view
	}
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
		anchors := make(map[int64]*discussionLink)
		if err := db.GetEngine(ctx).Table("paper_discussion_anchor").
			Select("paper_discussion_anchor.*, paper_revision.published_unix").
			Join("LEFT", "paper_revision", "paper_revision.repo_id = ? AND paper_revision.commit_id = paper_discussion_anchor.commit_id", opts.RepoID).
			In("issue_id", ids).Find(&anchors); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		for _, a := range anchors {
			a.PassageURL = paper_service.PassageURL(ctx.Repo.RepoLink, a.CommitID, a.Section)
			a.Section = strings.TrimPrefix(a.Section, "user-content-")
		}
		ctx.Data["PaperAnchors"] = anchors
	}
	ctx.Data["PaperTopics"] = topics
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(opts.PageSize).CurPage(opts.Page).Build()
	if sha := ctx.FormString("commit"); ctx.Repo.Permission.CanRead(unit.TypeCode) && git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), sha) {
		if err := repo_router.PrepareDiscussionPassage(ctx, sha, ctx.FormString("section")); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	ctx.Data["CanDiscuss"] = ctx.IsSigned && repo_router.CanStartDiscussion(ctx)
	ctx.Data["SuggestEdit"] = ctx.FormBool("suggest")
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
