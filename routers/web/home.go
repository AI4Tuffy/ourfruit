// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"net/http"
	"strconv"

	activities_model "github.com/AI4Tuffy/ourfruit/models/activities"
	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/sitemap"
	"github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/routers/web/explore"
	user_router "github.com/AI4Tuffy/ourfruit/routers/web/user"
	"github.com/AI4Tuffy/ourfruit/services/context"

	"xorm.io/builder"
)

const (
	tplHome        templates.TplName = "home"
	tplExploreHome templates.TplName = "explore/home"
)

func Home(ctx *context.Context) {
	// Older links to the public feed include the view, even when paging.
	if ctx.FormString("view") != "" || ctx.FormString("min_evidence") != "" {
		ctx.Redirect(setting.AppSubURL + "/explore?" + ctx.Req.URL.RawQuery)
		return
	}
	if ctx.IsSigned {
		user_router.Dashboard(ctx)
		return
	}
	if setting.LandingPageURL != setting.LandingPageHome {
		ctx.Redirect(setting.AppSubURL + string(setting.LandingPageURL))
		return
	}
	// Check auto-login.
	if ctx.GetSiteCookie(setting.CookieRememberName) != "" {
		ctx.Redirect(setting.AppSubURL + "/user/login")
		return
	}

	ctx.Data["PageIsHome"] = true
	ctx.HTML(http.StatusOK, tplHome)
}

func ExploreHome(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("explore_title")
	ctx.Data["PageIsExploreFeed"] = true
	ctx.Data["ShowRepoOwnerOnList"] = true
	if err := prepareExplorePapers(ctx); err != nil {
		if errors.Is(err, repo_model.ErrPaperViewRetired) {
			ctx.HTML(http.StatusGone, "paper/feed_retired")
			return
		}
		if errors.Is(err, util.ErrInvalidArgument) {
			ctx.HTTPError(http.StatusBadRequest)
			return
		}
		ctx.ServerErrorAuto(err)
		return
	}
	if err := prepareExploreSide(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.HTML(http.StatusOK, tplExploreHome)
}

// prepareExplorePapers loads the same public papers for every visitor.
func prepareExplorePapers(ctx *context.Context) error {
	page := max(ctx.FormInt("page"), 1)
	opts := repo_model.SearchRepoOptions{
		ListOptions:          db.ListOptions{Page: page, PageSize: setting.UI.ExplorePagingNum},
		AllPublic:            true,
		IncludePaperMetadata: true,
		PublishedOnly:        true,
	}
	view := ctx.FormString("view")
	ctx.Data["PlayHeroIntro"] = view == "" // switching the paper view reloads the page and must not replay it
	view = util.IfZero(view, "trending")
	filter := view
	if view == "trending" { // the papers without recent activity follow, latest first
		order, err := paper_model.TrendingOrder(ctx)
		if err != nil {
			return err
		}
		opts.OrderBy, filter = order, "latest"
	}
	if err := opts.SetPaperView(filter, ctx.FormString("min_evidence")); err != nil {
		return err
	}
	ctx.Data["PaperView"] = view
	ctx.Data["PaperViews"] = append([]string{"trending"}, repo_model.PaperViews...)
	repos, count, err := repo_model.SearchRepository(ctx, opts)
	if err != nil {
		return err
	}
	if int64(page*opts.PageSize) < count {
		ctx.Data["NextPage"] = page + 1
	}
	metas, err := paper_model.GetPaperMetadataByRepoIDs(ctx, repos.IDs())
	if err != nil {
		return err
	}

	topics, err := paper_model.FindPublishedPaperTopics(ctx, nil, 0, "", 6)
	if err != nil {
		return err
	}

	ctx.Data["Repos"] = repos
	ctx.Data["IncludePaperMetadata"] = true
	ctx.Data["PaperMetadataMap"] = metas
	ctx.Data["PaperTopics"] = topics
	return explore.PreparePaperFeed(ctx, repos, metas)
}

// prepareExploreSide loads the unread notifications of the doer and the discussions recently active on public papers.
func prepareExploreSide(ctx *context.Context) error {
	const limit = 5
	if ctx.IsSigned {
		notifications, _, err := user_router.FindNotifications(ctx, activities_model.FindNotificationOptions{
			ListOptions: db.ListOptions{PageSize: limit},
			UserID:      ctx.Doer.ID,
			Status:      []activities_model.NotificationStatus{activities_model.NotificationStatusUnread},
		})
		if err != nil {
			return err
		}
		ctx.Data["HomeNotifications"] = notifications
	}

	discussions, err := issues_model.Issues(ctx, &issues_model.IssuesOptions{
		Paginator: &db.ListOptions{PageSize: limit},
		RepoCond: builder.In("issue.repo_id", builder.Select("id").From("repository").
			Where(repo_model.AccessibleRepositoryCondition(nil, unit.TypeIssues).And(builder.In("id", builder.Select("repo_id").From("paper_metadata").Where(builder.Gt{"latest_revision_id": 0}))))),
		IsPull:   optional.Some(false),
		IsClosed: optional.Some(false),
		SortType: "recentupdate",
	})
	if err != nil {
		return err
	}
	if _, err := discussions.LoadRepositories(ctx); err != nil {
		return err
	}
	ctx.Data["RecentDiscussions"] = discussions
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
