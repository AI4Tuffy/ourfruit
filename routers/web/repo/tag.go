// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"net/http"
	"strings"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
)

const (
	tplTagsList templates.TplName = "repo/tag/list"
)

type tagListItem struct {
	TagName         string
	Sha1            string
	CreatedUnix     timeutil.TimeStamp
	IsPaperRevision bool
}

// TagsList render tags list page
func TagsList(ctx *context.Context) {
	ctx.Data["PageIsTagList"] = true
	ctx.Data["Title"] = ctx.Tr("repo.release.tags")

	namePattern := ctx.FormTrim("q")
	page := max(ctx.FormInt("page"), 1)
	pageSize := ctx.FormInt("limit")
	if pageSize == 0 {
		pageSize = setting.Repository.Release.DefaultPagingNum
	}
	if pageSize > setting.API.MaxResponseItems {
		pageSize = setting.API.MaxResponseItems
	}

	allTags, _, err := ctx.Repo.GitRepo.GetTagInfos(ctx, 0, 0)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	lowerPattern := strings.ToLower(namePattern)
	filtered := make([]tagListItem, 0, len(allTags))
	for _, t := range allTags {
		if lowerPattern != "" && !strings.Contains(strings.ToLower(t.Name), lowerPattern) {
			continue
		}
		var createdUnix timeutil.TimeStamp
		if !t.CommitDate.IsZero() {
			createdUnix = timeutil.TimeStamp(t.CommitDate.Unix())
		}
		filtered = append(filtered, tagListItem{
			TagName:         t.Name,
			Sha1:            t.Object.String(),
			CreatedUnix:     createdUnix,
			IsPaperRevision: paper_model.IsPaperRevisionTag(t.Name),
		})
	}

	count := int64(len(filtered))
	paged := util.PaginateSlice(filtered, page, pageSize)

	ctx.Data["Keyword"] = namePattern
	ctx.Data["Releases"] = paged
	ctx.Data["TagCount"] = count

	pager := context.NewPagerBuilder(ctx).TotalCount(count).PerPageLimit(pageSize).CurPage(page).Build()
	ctx.Data["Page"] = pager
	ctx.Data["PageIsViewCode"] = true
	ctx.HTML(http.StatusOK, tplTagsList)
}

// DeleteTag deletes a tag
func DeleteTag(ctx *context.Context) {
	tagName := ctx.FormString("tag")
	if tagName == "" {
		ctx.NotFound()
		return
	}

	if err := repo_service.DeleteTagByName(ctx, ctx.Repo.Repository, tagName, ctx.Doer); err != nil {
		if repo_service.IsErrProtectedTagName(err) {
			ctx.Flash.Error(ctx.Tr("repo.release.tag_name_protected"))
		} else if errors.Is(err, repo_service.ErrPaperRevisionImmutable) {
			ctx.Flash.Error(ctx.Tr("repo.paper.revision_immutable"))
		} else {
			ctx.Flash.Error("DeleteTagByName: " + err.Error())
		}
	} else {
		ctx.Flash.Success(ctx.Tr("repo.release.deletion_tag_success"))
	}
	ctx.JSONRedirect(ctx.Repo.RepoLink + "/tags")
}
