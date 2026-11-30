// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package web

import (
	"net/http"
	"strconv"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/sitemap"
	"github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

const tplHome templates.TplName = "home"

func Home(ctx *context.Context) {
	if !ctx.IsSigned {
		if setting.LandingPageURL != setting.LandingPageHome {
			ctx.Redirect(setting.AppSubURL + string(setting.LandingPageURL))
			return
		}
		// Check auto-login.
		if ctx.GetSiteCookie(setting.CookieRememberName) != "" {
			ctx.Redirect(setting.AppSubURL + "/user/login")
			return
		}
	}

	ctx.Data["PageIsHome"] = true
	ctx.Data["ShowRepoOwnerOnList"] = true
	if err := prepareHomePapers(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.HTML(http.StatusOK, tplHome)
}

const homeListSize = 8

type homeCitedPaper struct {
	Repo  *repo_model.Repository
	Title string
	Count int64
}

// prepareHomePapers loads the public papers shown on the home page, which is the same for every visitor.
func prepareHomePapers(ctx *context.Context) error {
	opts := repo_model.SearchRepoOptions{
		ListOptions:          db.ListOptions{PageSize: homeListSize},
		OrderBy:              repo_model.OrderByFlatMap["latestpublished"],
		AllPublic:            true,
		IncludePaperMetadata: true,
		PublishedOnly:        true,
	}
	view := ctx.FormString("view")
	if view == "" {
		view = "latest"
	}
	if err := opts.SetPaperView(view, ctx.FormString("min_evidence")); err != nil {
		return err
	}
	ctx.Data["PaperView"] = view
	ctx.Data["PaperViews"] = repo_model.PaperViews
	repos, _, err := repo_model.SearchRepository(ctx, opts)
	if err != nil {
		return err
	}
	mostCited, err := paper_model.FindMostCitedPapers(ctx, nil, 5)
	if err != nil {
		return err
	}
	citedIDs := make([]int64, 0, len(mostCited))
	for _, row := range mostCited {
		citedIDs = append(citedIDs, row.CitedRepoID)
	}
	paperIDs := append(repos.IDs(), citedIDs...)
	metas, err := paper_model.GetPaperMetadataByRepoIDs(ctx, paperIDs)
	if err != nil {
		return err
	}
	citedRepos, err := repo_model.GetRepositoriesMapByIDs(ctx, citedIDs)
	if err != nil {
		return err
	}
	cited := make([]*homeCitedPaper, 0, len(mostCited))
	for _, row := range mostCited {
		if repo := citedRepos[row.CitedRepoID]; repo != nil {
			item := &homeCitedPaper{Repo: repo, Title: repo.Name, Count: row.Count}
			if meta := metas[repo.ID]; meta != nil {
				item.Title = meta.Title
			}
			cited = append(cited, item)
		}
	}

	topics, err := paper_model.FindPublishedPaperTopics(ctx, nil, 12)
	if err != nil {
		return err
	}

	ctx.Data["Repos"] = repos
	ctx.Data["IncludePaperMetadata"] = true
	ctx.Data["PaperMetadataMap"] = metas
	ctx.Data["MostCitedPapers"] = cited
	ctx.Data["PaperTopics"] = topics
	return nil
}

// HomeSitemap renders the main sitemap
func HomeSitemap(ctx *context.Context) {
	m := sitemap.NewSitemapIndex()
	if !setting.Service.Explore.DisableUsersPage {
		_, cnt, err := user_model.SearchUsers(ctx, user_model.SearchUserOptions{
			Types:       []user_model.UserType{user_model.UserTypeIndividual},
			ListOptions: db.ListOptions{PageSize: 1},
			IsActive:    optional.Some(true),
			Visible:     []structs.VisibleType{structs.VisibleTypePublic},
		})
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		count := int(cnt)
		idx := 1
		for i := 0; i < count; i += setting.UI.SitemapPagingNum {
			m.Add(sitemap.URL{URL: setting.AppURL + "explore/users/sitemap-" + strconv.Itoa(idx) + ".xml"})
			idx++
		}
	}

	_, cnt, err := repo_model.SearchRepository(ctx, repo_model.SearchRepoOptions{
		ListOptions: db.ListOptions{
			PageSize: 1,
		},
		Actor:     ctx.Doer,
		AllPublic: true,
	})
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	count := int(cnt)
	idx := 1
	for i := 0; i < count; i += setting.UI.SitemapPagingNum {
		m.Add(sitemap.URL{URL: setting.AppURL + "explore/repos/sitemap-" + strconv.Itoa(idx) + ".xml"})
		idx++
	}

	ctx.Resp.Header().Set("Content-Type", "text/xml")
	if _, err := m.WriteTo(ctx.Resp); err != nil {
		log.Error("Failed writing sitemap: %v", err)
	}
}
