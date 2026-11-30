// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"net/http"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/utils"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

func ListSignals(kind string) func(*context.APIContext) {
	return func(ctx *context.APIContext) {
		var rev *paper_model.Revision
		var err error
		if ctx.FormString("revision") == "" {
			rev, err = paper_model.GetLatestPaperRevision(ctx, ctx.Repo.Repository.ID)
		} else {
			rev, err = paper_model.ResolvePaperRevision(ctx, ctx.Repo.Repository.ID, ctx.FormInt64("revision"))
		}
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		opts := paper_model.VerificationOptions{ListOptions: utils.GetListOptions(ctx), RevisionID: rev.ID, Kind: kind}
		rows, total, err := db.FindAndCount[paper_model.Verification](ctx, &opts)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		items := make([]api.PaperSignal, 0, len(rows))
		for _, r := range rows {
			items = append(items, api.PaperSignal{PaperSignalOption: api.PaperSignalOption{Revision: r.RevisionID, Verdict: r.Verdict, Summary: r.Summary, EvidenceURL: r.EvidenceURL, DiscussionID: r.DiscussionID}, UserID: r.UserID, SelfReported: r.SelfReported})
		}
		ctx.SetLinkHeader(total, opts.PageSize)
		ctx.SetTotalCountHeader(total)
		ctx.JSON(http.StatusOK, items)
	}
}

func RecordSignal(kind string) func(*context.APIContext) {
	return func(ctx *context.APIContext) {
		result, err := paper_service.RecordSignal(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo, ctx.Repo.Permission, ctx.Doer, kind, *web.GetForm[*api.PaperSignalOption](ctx))
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		ctx.JSON(http.StatusCreated, result)
	}
}

func Retract(ctx *context.APIContext) {
	if err := paper_service.Retract(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("id"), web.GetForm[*api.RetractPaperOption](ctx).Reason); err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func SaveBookmark(ctx *context.APIContext) {
	if err := paper_service.Bookmark(ctx, ctx.Repo.Repository.ID, ctx.Doer.ID, *web.GetForm[*api.PaperBookmarkOption](ctx)); err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func RemoveBookmark(ctx *context.APIContext) {
	if err := db.DeleteBeans(ctx, &paper_model.Bookmark{UserID: ctx.Doer.ID, RepoID: ctx.Repo.Repository.ID}); err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func ListBookmarks(ctx *context.APIContext) {
	page := utils.GetListOptions(ctx)
	rows, total, err := paper_model.ListBookmarks(ctx, ctx.Doer, page)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	items := make([]api.PaperBookmark, 0, len(rows))
	for _, r := range rows {
		items = append(items, api.PaperBookmark{Repository: r.OwnerName + "/" + r.Name, Collection: r.Collection, LastReadVersion: r.LastReadVersion, LatestVersion: r.LatestVersion})
	}
	ctx.SetLinkHeader(total, page.PageSize)
	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, items)
}

func ListCitations(ctx *context.APIContext) {
	var rev *paper_model.Revision
	var err error
	if ctx.FormString("revision") != "" {
		rev, err = paper_model.ResolvePaperRevision(ctx, ctx.Repo.Repository.ID, ctx.FormInt64("revision"))
	} else {
		rev, err = paper_model.GetLatestPaperRevision(ctx, ctx.Repo.Repository.ID)
	}
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	page := utils.GetListOptions(ctx)
	rows, total, err := paper_model.FindPaperReferencesPage(ctx, ctx.Doer, rev.ID, page)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.SetLinkHeader(total, page.PageSize)
	ctx.SetTotalCountHeader(total)
	items := make([]api.PaperReference, 0, len(rows))
	for _, r := range rows {
		items = append(items, api.PaperReference{RepoID: r.CitedRepoID, Revision: r.CitedReleaseID, Relation: string(r.Relation)})
	}
	ctx.JSON(http.StatusOK, items)
}
