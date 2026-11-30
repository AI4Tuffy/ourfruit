// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

func Verifications(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.verifications")
	ctx.Data["PageIsVerifications"] = true
	opts := paper_service.Revisions(ctx.Repo.Repository.ID)
	opts.ListOptions = db.ListOptionsAll
	revs, _, err := paper_model.FindPaperRevisions(ctx, &opts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Revisions"] = revs
	if len(revs) == 0 && ctx.FormString("revision") == "" {
		ctx.HTML(http.StatusOK, "paper/verifications")
		return
	}
	var rev *paper_model.Revision
	if ctx.FormString("revision") != "" {
		rev, err = paper_model.ResolvePaperRevision(ctx, ctx.Repo.Repository.ID, ctx.FormInt64("revision"))
		if errors.Is(err, util.ErrNotExist) {
			ctx.NotFound()
			return
		}
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	} else {
		rev = revs[0]
	}
	ctx.Data["PaperRevision"] = rev
	counts, err := paper_model.VerificationCounts(ctx, rev, ctx.Repo.Permission.CanRead(unit.TypeIssues))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Counts"] = counts
	ctx.Data["Status"] = paper_service.Status(rev, counts)
	if ctx.IsSigned {
		self, err := paper_service.IsRevisionAuthor(ctx, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, rev)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["SelfReport"] = self
	}
	kind := paper_service.Attestation
	if ctx.FormString("tab") == paper_service.Endorsement {
		kind = paper_service.Endorsement
	}
	ctx.Data["Kind"] = kind
	list := paper_model.VerificationOptions{RevisionID: rev.ID, Kind: kind, ListOptions: db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}}
	rows, total, err := db.FindAndCount[paper_model.Verification](ctx, &list)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ids := make([]int64, 0, len(rows))
	var topics []int64
	for _, r := range rows {
		ids = append(ids, r.UserID)
		if r.DiscussionID != 0 {
			topics = append(topics, r.DiscussionID)
		}
	}
	if len(topics) > 0 && ctx.Repo.Permission.CanRead(unit.TypeIssues) {
		var issues []struct{ ID, Index int64 }
		if err := db.GetEngine(ctx).Table("issue").In("id", topics).Where("repo_id = ?", rev.RepoID).Cols("id", "index").Find(&issues); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		indices := make(map[int64]int64, len(issues))
		for _, i := range issues {
			indices[i.ID] = i.Index
		}
		ctx.Data["DiscussionIndices"] = indices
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
	opt := api.PaperSignalOption{Revision: ctx.FormInt64("revision"), Summary: ctx.FormString("summary"), Verdict: ctx.FormString("verdict"), EvidenceURL: ctx.FormString("evidence_url"), DiscussionID: ctx.FormInt64("discussion_id")}
	kind := ctx.FormString("kind")
	if _, err := paper_service.RecordSignal(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, kind, opt); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s/verifications?revision=%d&tab=%s", ctx.Repo.RepoLink, opt.Revision, kind))
}

func Retract(ctx *context.Context) {
	if err := paper_service.Retract(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("id"), ctx.FormString("reason")); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(fmt.Sprintf("%s?revision=%d", ctx.Repo.RepoLink, ctx.PathParamInt64("id")))
}

func SetBookmark(ctx *context.Context) {
	var err error
	if ctx.FormBool("remove") {
		err = db.DeleteBeans(ctx, &paper_model.Bookmark{RepoID: ctx.Repo.Repository.ID, UserID: ctx.Doer.ID})
	} else {
		err = paper_service.Bookmark(ctx, ctx.Repo.Repository.ID, ctx.Doer.ID, api.PaperBookmarkOption{Revision: ctx.FormInt64("revision"), Collection: ctx.FormString("collection")})
	}
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ctx.JSONRedirect(setting.AppSubURL + "/bookmarks")
}

func Bookmarks(ctx *context.Context) {
	page := db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}
	rows, total, err := paper_model.ListBookmarks(ctx, ctx.Doer, page)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Title"] = ctx.Tr("repo.paper.bookmarks")
	ctx.Data["Bookmarks"] = rows
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(page.PageSize).CurPage(page.Page).Build()
	ctx.HTML(http.StatusOK, "paper/bookmarks")
}
