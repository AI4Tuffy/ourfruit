// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"net/http"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/utils"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

func ListInvitations(ctx *context.APIContext) {
	page := utils.GetListOptions(ctx)
	rows, total, err := paper_model.Invitations(ctx, ctx.Doer, page)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	items := make([]api.PaperInvitation, 0, len(rows))
	for _, r := range rows {
		items = append(items, api.PaperInvitation{Repository: r.OwnerName + "/" + r.Name})
	}
	ctx.SetLinkHeader(total, page.PageSize)
	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, items)
}

func ListAuthors(ctx *context.APIContext) {
	rows, _, err := paper_service.DraftAuthors(ctx, ctx.Repo.Repository.ID, ctx.Doer, ctx.Repo.Permission)
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	page := utils.GetListOptions(ctx)
	start, size := page.GetSkipTake()
	ctx.SetLinkHeader(int64(len(rows)), size)
	ctx.SetTotalCountHeader(int64(len(rows)))
	start = min(max(start, 0), len(rows))
	ctx.JSON(http.StatusOK, rows[start:min(start+size, len(rows))])
}

func ChangeAuthor(ctx *context.APIContext) {
	opt := web.GetForm[*api.PaperAuthorOption](ctx)
	if err := paper_service.ChangeAuthor(ctx, ctx.Repo.Repository, ctx.Doer, ctx.Repo.Permission, *opt); err != nil {
		ctx.APIErrorAuto(err)
		return
	}
	ctx.Status(http.StatusNoContent)
}
