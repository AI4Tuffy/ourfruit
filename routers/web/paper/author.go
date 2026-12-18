// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"net/http"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

func Invitations(ctx *context.Context) {
	page := db.ListOptions{Page: max(1, ctx.FormInt("page")), PageSize: setting.UI.IssuePagingNum}
	rows, total, err := paper_model.Invitations(ctx, ctx.Doer, page)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Title"] = ctx.Tr("repo.paper.invitations")
	ctx.Data["PageIsInvitations"] = true
	ctx.Data["Invitations"] = rows
	ctx.Data["Page"] = context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(page.PageSize).CurPage(page.Page).Build()
	ctx.HTML(http.StatusOK, "paper/invitations")
}

func Authors(ctx *context.Context) {
	rows, manage, err := paper_service.DraftAuthors(ctx, ctx.Repo.Repository.ID, ctx.Doer, ctx.Repo.Permission)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Title"] = ctx.Tr("repo.paper.draft_authors")
	var first, last string
	for _, a := range rows {
		if a.Accepted {
			if first == "" {
				first = a.Login
			}
			last = a.Login
		}
	}
	ctx.Data["FirstAuthor"], ctx.Data["LastAuthor"] = first, last
	ctx.Data["DraftAuthors"] = rows
	ctx.Data["ManageAuthors"] = manage && ctx.Repo.Repository.CanContentChange()
	ctx.HTML(http.StatusOK, "paper/authors")
}

func ChangeAuthor(ctx *context.Context) {
	opt := api.PaperAuthorOption{Action: ctx.FormString("action"), Login: ctx.FormTrim("login")}
	if err := paper_service.ChangeAuthor(ctx, ctx.Repo.Repository, ctx.Doer, ctx.Repo.Permission, opt); err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	if ctx.FormBool("inbox") {
		ctx.JSONRedirect(setting.AppSubURL + "/-/author-invitations")
		return
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "/authors")
}
