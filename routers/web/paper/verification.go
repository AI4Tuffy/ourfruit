// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

type reportStat struct {
	Verdict           string
	Total, Affiliated int64
}

func prepareSignalActions(ctx *context.Context, rev *paper_model.Revision, counts *api.PaperReportSummary) (map[string]*paper_model.Verification, error) {
	mine := make(map[string]*paper_model.Verification)
	if !ctx.IsSigned || ctx.Repo.Repository.IsArchived || rev.RetractedUnix != 0 {
		return mine, nil
	}
	affiliated, err := paper_service.HasRevisionAffiliation(ctx, ctx.Repo.Permission, ctx.Doer, rev)
	if err != nil {
		return nil, err
	}
	ctx.Data["CanReport"] = true
	ctx.Data["CanEndorse"] = !affiliated
	if counts.Total() > 0 || counts.Endorsements+counts.AffiliatedEndorsements > 0 {
		rows, _, err := paper_model.ListVerifications(ctx, paper_model.VerificationOptions{
			RevisionID: rev.ID, UserID: ctx.Doer.ID, ListOptions: db.ListOptionsAll,
			CanReadIssues: paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer),
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			mine[row.Kind] = row
		}
	}
	ctx.Data["MySignals"] = mine
	return mine, nil
}

func Verifications(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.verifications")
	ctx.Data["PageIsVerifications"] = true
	var rev *paper_model.Revision
	var err error
	if ctx.FormString("revision") != "" {
		rev, err = paper_model.ResolvePaperRevision(ctx, ctx.Repo.Repository.ID, ctx.FormInt64("revision"))
		if errors.Is(err, util.ErrNotExist) {
			ctx.NotFound()
			return
		}
	} else {
		rev, err = paper_model.GetLatestPaperRevision(ctx, ctx.Repo.Repository.ID)
		if errors.Is(err, util.ErrNotExist) {
			ctx.HTML(http.StatusOK, "paper/verifications")
			return
		}
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["PaperRevision"] = rev
	ctx.Data["PaperCommit"] = rev.CommitID
	ctx.Data["FirstEditionID"], err = paper_service.FirstRevisionID(ctx, ctx.Repo.Repository.ID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	canReadIssues := paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer)
	counts, err := paper_model.VerificationCounts(ctx, rev, canReadIssues)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["ReportSummary"] = counts
	ctx.Data["EndorsementCount"] = counts.Endorsements + counts.AffiliatedEndorsements
	stats := []reportStat{
		{"reproduced", counts.Reproduced, counts.Affiliated.Reproduced},
		{"challenged", counts.Challenged, counts.Affiliated.Challenged},
		{"falsified", counts.Falsified, counts.Affiliated.Falsified},
	}
	ctx.Data["ReportStats"] = stats
	if counts.OpenChallenges != nil {
		ctx.Data["ShowOpenChallenges"] = true
		ctx.Data["OpenChallengeCount"] = *counts.OpenChallenges
	}
	mine, err := prepareSignalActions(ctx, rev, counts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	var topics []int64
	if report := mine[paper_service.Attestation]; report != nil && report.DiscussionID != 0 {
		topics = append(topics, report.DiscussionID)
	}
	var authorships []*paper_model.Authorship
	if ctx.IsSigned {
		frozen, err := paper_model.Authors(ctx, rev.RepoID, rev.ID)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["AccountByline"] = len(frozen) > 0
		authorPage := db.ListOptions{Page: max(1, ctx.FormInt("author_page")), PageSize: setting.UI.IssuePagingNum}
		authorPage.SetDefaultValues()
		var authorCount int64
		authorships, authorCount, err = paper_model.ListAuthorships(ctx, rev.ID, ctx.Doer.ID, rev.PublisherID, authorPage)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["Authorships"] = authorships
		ctx.Data["AuthorshipPage"] = context.NewPagerBuilder(ctx).TotalCount(authorCount).PerPageLimit(authorPage.PageSize).CurPage(authorPage.Page).Build().Paginator
	}
	kind := paper_service.Attestation
	if ctx.FormString("tab") == paper_service.Endorsement {
		kind = paper_service.Endorsement
	}
	verdict := ctx.FormString("verdict")
	if verdict != "" {
		i := slices.IndexFunc(stats, func(stat reportStat) bool { return stat.Verdict == verdict })
		if i < 0 || kind != paper_service.Attestation {
			ctx.HTTPError(http.StatusBadRequest)
			return
		}
		ctx.Data["AffiliatedReportCount"] = stats[i].Affiliated
		ctx.Data["UnconfirmedReportCount"] = stats[i].Total - stats[i].Affiliated
	}
	ctx.Data["Kind"] = kind
	ctx.Data["Verdict"] = verdict
	list := paper_model.VerificationOptions{RevisionID: rev.ID, Kind: kind, Verdict: verdict, CanReadIssues: canReadIssues, ListOptions: db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}}
	rows, total, err := paper_model.ListVerifications(ctx, list)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ids := make([]int64, 0, len(rows)+len(authorships))
	for _, a := range authorships {
		ids = append(ids, a.UserID)
	}
	for _, r := range rows {
		ids = append(ids, r.UserID)
		if r.DiscussionID != 0 {
			topics = append(topics, r.DiscussionID)
		}
	}
	indices := make(map[int64]int64, len(topics))
	if len(topics) > 0 && canReadIssues {
		var issues []struct{ ID, Index int64 }
		if err := db.GetEngine(ctx).Table("issue").In("id", topics).Where("repo_id = ?", rev.RepoID).Cols("id", "index").Find(&issues); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		for _, i := range issues {
			indices[i.ID] = i.Index
		}
	}
	ctx.Data["DiscussionIndices"] = indices
	if report := mine[paper_service.Attestation]; report != nil {
		ctx.Data["ReportDiscussionIndex"] = indices[report.DiscussionID]
		ctx.Data["ReportVerdict"] = report.Verdict
	} else if index := ctx.FormInt64("discussion_index"); index > 0 && canReadIssues && ctx.Data["CanReport"] == true {
		var anchor paper_model.DiscussionAnchor
		found, err := db.GetEngine(ctx).Table(new(paper_model.DiscussionAnchor)).
			Join("INNER", "issue", "issue.id = paper_discussion_anchor.issue_id").
			Where("issue.repo_id = ? AND issue.`index` = ? AND paper_discussion_anchor.commit_id = ?", rev.RepoID, index, rev.CommitID).
			Select("paper_discussion_anchor.topic_type").Get(&anchor)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		if found {
			ctx.Data["ReportDiscussionIndex"] = index
			if anchor.TopicType == "challenge" {
				ctx.Data["ReportVerdict"] = "challenged"
			}
		}
	}
	users, err := user_model.GetUsersMapByIDs(ctx, ids)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["SignalUsers"] = users
	ctx.Data["Signals"] = rows
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(list.PageSize).CurPage(list.Page).Build()
	ctx.HTML(http.StatusOK, "paper/verifications")
}

func SubmitSignal(ctx *context.Context) {
	opt := api.PaperSignalOption{Revision: ctx.FormInt64("revision"), Summary: ctx.FormString("summary"), Verdict: ctx.FormString("verdict"), EvidenceURL: ctx.FormString("evidence_url"), DeclaredCoauthor: ctx.FormBool("declared_coauthor")}
	if ctx.FormString("discussion_index") != "" {
		if !paper_service.CanReadReportDiscussions(ctx.Repo.Permission, ctx.Doer) {
			ctx.JSONErrorAuto(util.ErrPermissionDenied)
			return
		}
		topic, err := issues_model.GetIssueByIndex(ctx, ctx.Repo.Repository.ID, ctx.FormInt64("discussion_index"))
		if issues_model.IsErrIssueNotExist(err) {
			ctx.JSONErrorAuto(util.ErrInvalidArgument)
			return
		}
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		opt.DiscussionID = topic.ID
	}
	kind := ctx.FormString("kind")
	if _, err := paper_service.RecordSignal(ctx, ctx.Repo.Repository, ctx.Repo.Permission, ctx.Doer, kind, opt); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/verifications?revision=%d&tab=%s", ctx.Repo.RepoLink, opt.Revision, kind))
}

func WithdrawSignal(ctx *context.Context) {
	revisionID := ctx.FormInt64("revision")
	kind := ctx.FormString("kind")
	if err := paper_service.WithdrawSignal(ctx, ctx.Repo.Repository.ID, revisionID, ctx.Doer.ID, kind); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/verifications?revision=%d&tab=%s", ctx.Repo.RepoLink, revisionID, kind))
}

func ConfirmAuthorship(ctx *context.Context) {
	revisionID := ctx.FormInt64("revision")
	userID := ctx.FormInt64("user_id")
	if userID == 0 {
		userID = ctx.Doer.ID
	}
	if name := strings.TrimSpace(ctx.FormString("username")); name != "" {
		user, err := user_model.GetUserByName(ctx, name)
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		userID = user.ID
	}
	if err := paper_service.ConfirmAuthorship(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Doer, revisionID, userID, ctx.FormString("byline")); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/verifications?revision=%d", ctx.Repo.RepoLink, revisionID))
}

func RemoveAuthorship(ctx *context.Context) {
	revisionID := ctx.FormInt64("revision")
	if err := paper_service.RemoveAuthorship(ctx, ctx.Repo.Repository.ID, revisionID, ctx.Doer, ctx.FormInt64("user_id")); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/verifications?revision=%d", ctx.Repo.RepoLink, revisionID))
}

func Retract(ctx *context.Context) {
	if err := paper_service.Retract(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("id"), ctx.FormString("reason")); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s?revision=%d", ctx.Repo.RepoLink, ctx.PathParamInt64("id")))
}

func SetBookmark(ctx *context.Context) {
	repoID, userID := ctx.Repo.Repository.ID, ctx.Doer.ID
	switch {
	case ctx.FormBool("remove"):
		if err := db.DeleteBeans(ctx, &paper_model.Bookmark{RepoID: repoID, UserID: userID}); err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		ctx.JSONOK()
	case ctx.FormBool("save_for_later"):
		if err := paper_model.SaveForLater(ctx, userID, repoID); err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		ctx.Data["Saved"] = true
		ctx.HTML(http.StatusOK, "paper/shared/feed_bookmark")
	default:
		if err := paper_service.Bookmark(ctx, repoID, userID, api.PaperBookmarkOption{Revision: ctx.FormInt64("revision"), Collection: ctx.FormString("collection")}); err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		ctx.JSONRedirect(setting.AppSubURL + "/bookmarks")
	}
}

func Bookmarks(ctx *context.Context) {
	page := db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}
	opts := paper_model.BookmarkListOptions{ListOptions: page, Keyword: ctx.FormTrim("q"), View: ctx.FormString("view")}
	if opts.View != "updated" && opts.View != "unread" {
		opts.View = ""
	}
	rows, total, err := paper_model.ListBookmarks(ctx, ctx.Doer, opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if len(rows) == 0 && page.Page > 1 {
		query := ctx.Req.URL.Query()
		query.Del("page")
		ctx.Redirect(setting.AppSubURL + "/bookmarks?" + query.Encode())
		return
	}
	ctx.Data["Title"] = ctx.Tr("repo.paper.bookmarks")
	ctx.Data["PageIsBookmarks"] = true
	ctx.Data["Bookmarks"] = rows
	ctx.Data["Keyword"] = opts.Keyword
	ctx.Data["BookmarkView"] = opts.View
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(page.PageSize).CurPage(page.Page).Build()
	ctx.HTML(http.StatusOK, "paper/bookmarks")
}
