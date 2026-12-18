// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package explore

import (
	"errors"
	"net/http"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/sitemap"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

const (
	// tplExploreRepos explore repositories page template
	tplExploreRepos templates.TplName = "explore/repos"
)

func PreparePaperFeed(ctx *context.Context, repos repo_model.RepositoryList, metas map[int64]*paper_model.Metadata) error {
	summaries, err := paper_model.PublicFeedReportSummaries(ctx, repos, metas)
	if err != nil {
		return err
	}
	ctx.Data["PaperReportSummaries"] = summaries
	if ctx.IsSigned {
		ctx.Data["BookmarkedPapers"], err = paper_model.BookmarkedRepoIDs(ctx, ctx.Doer.ID, repos.IDs())
	}
	return err
}

// RepoSearchOptions when calling search repositories
type RepoSearchOptions struct {
	OwnerID              int64
	Private              bool
	Restricted           bool
	PageSize             int
	IncludePaperMetadata bool
	PublishedOnly        bool
	DefaultSort          string
	TplName              templates.TplName
}

// RenderRepoSearch render repositories search page
// This function is also used to render the Admin Repository Management page.
func RenderRepoSearch(ctx *context.Context, opts *RepoSearchOptions) {
	// Sitemap index for sitemap paths
	page := ctx.PathParamInt("idx")
	isSitemap := ctx.PathParam("idx") != ""
	if page <= 1 {
		page = ctx.FormInt("page")
	}

	if page <= 0 {
		page = 1
	}

	if isSitemap {
		opts.PageSize = setting.UI.SitemapPagingNum
	}

	var (
		repos   []*repo_model.Repository
		count   int64
		err     error
		orderBy db.SearchOrderBy
	)

	sortOrder := ctx.FormString("sort")
	if sortOrder == "" {
		if opts.DefaultSort != "" {
			sortOrder = opts.DefaultSort
		} else {
			sortOrder = setting.UI.ExploreDefaultSort
		}
	}

	if order, ok := repo_model.OrderByFlatMap[sortOrder]; ok {
		orderBy = order
	} else {
		sortOrder = "recentupdate"
		orderBy = db.SearchOrderByRecentUpdated
	}
	ctx.Data["SortType"] = sortOrder

	keyword := ctx.FormTrim("q")

	topicOnly := ctx.FormBool("topic")
	ctx.Data["TopicOnly"] = topicOnly

	archived := ctx.FormOptionalBool("archived")
	ctx.Data["IsArchived"] = archived

	mirror := ctx.FormOptionalBool("mirror")
	ctx.Data["IsMirror"] = mirror

	private := ctx.FormOptionalBool("private")
	ctx.Data["IsPrivate"] = private

	searchOpts := repo_model.SearchRepoOptions{
		ListOptions: db.ListOptions{
			Page:     page,
			PageSize: opts.PageSize,
		},
		Actor:                ctx.Doer,
		OrderBy:              orderBy,
		Private:              opts.Private,
		Keyword:              keyword,
		OwnerID:              opts.OwnerID,
		AllPublic:            true,
		AllLimited:           true,
		TopicOnly:            topicOnly,
		IncludeDescription:   setting.UI.SearchRepoDescription,
		IncludePaperMetadata: opts.IncludePaperMetadata,
		PublishedOnly:        opts.PublishedOnly,
		Archived:             archived,
		Mirror:               mirror,
		IsPrivate:            private,
	}
	if opts.PublishedOnly && opts.IncludePaperMetadata {
		switch sortOrder {
		case "recentupdate":
			searchOpts.OrderBy = repo_model.SearchOrderByPaperRevision
		case "alphabetically":
			searchOpts.OrderBy = repo_model.SearchOrderByPaperTitle
		}
		view := ctx.FormString("view")
		if view == "" {
			view = "latest"
		}
		if err := searchOpts.SetPaperView(view, ctx.FormString("min_evidence")); err != nil {
			if errors.Is(err, repo_model.ErrPaperViewRetired) {
				ctx.HTML(http.StatusGone, "paper/feed_retired")
				return
			}
			ctx.HTTPError(http.StatusBadRequest)
			return
		}
		ctx.Data["PaperView"] = view
		ctx.Data["PaperViews"] = repo_model.PaperViews
		ctx.Data["MinEvidence"] = ctx.FormString("min_evidence")
	}
	repos, count, err = repo_model.SearchRepository(ctx, searchOpts)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if isSitemap {
		m := sitemap.NewSitemap()
		for _, item := range repos {
			m.Add(sitemap.URL{URL: item.HTMLURL(), LastMod: item.UpdatedUnix.AsTimePtr()})
		}
		ctx.Resp.Header().Set("Content-Type", "text/xml")
		if _, err := m.WriteTo(ctx.Resp); err != nil {
			log.Error("Failed writing sitemap: %v", err)
		}
		return
	}

	ctx.Data["IncludePaperMetadata"] = opts.IncludePaperMetadata
	if opts.IncludePaperMetadata && len(repos) > 0 {
		paperMetaMap, err := paper_model.GetPaperMetadataByRepoIDs(ctx, repo_model.RepositoryList(repos).IDs())
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["PaperMetadataMap"] = paperMetaMap
		if searchOpts.PaperView != "" {
			if err := PreparePaperFeed(ctx, repos, paperMetaMap); err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
	}

	ctx.Data["Keyword"] = keyword
	ctx.Data["Total"] = count
	ctx.Data["Repos"] = repos

	pager := context.NewPagerBuilder(ctx).TotalCount(count).PerPageLimit(opts.PageSize).CurPage(page).Build()
	ctx.Data["Page"] = pager

	ctx.HTML(http.StatusOK, opts.TplName)
}

// Repos render explore repositories page
func Repos(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("home.my_papers")
	ctx.Data["ShowRepoOwnerOnList"] = true
	ctx.Data["PageIsExploreRepositories"] = true

	RenderRepoSearch(ctx, PaperSearchOptions(ctx, tplExploreRepos))
}

// PaperSearchOptions returns the options for listing the site's papers on the explore page
func PaperSearchOptions(ctx *context.Context, tplName templates.TplName) *RepoSearchOptions {
	return &RepoSearchOptions{
		PageSize:             setting.UI.ExplorePagingNum,
		TplName:              tplName,
		IncludePaperMetadata: true,
		PublishedOnly:        true,
		DefaultSort:          "latestpublished",
	}
}
