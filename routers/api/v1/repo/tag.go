// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/AI4Tuffy/ourfruit/modules/git"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/utils"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/convert"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
)

// ListTags list all the tags of a repository
func ListTags(ctx *context.APIContext) {
	listOpts := utils.GetListOptions(ctx)

	tags, total, err := ctx.Repo.GitRepo.GetTagInfos(ctx, listOpts.Page, listOpts.PageSize)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	apiTags := make([]*api.Tag, len(tags))
	for i := range tags {
		apiTags[i] = convert.ToTag(ctx.Repo.Repository, tags[i])
	}

	ctx.SetTotalCountHeader(int64(total))
	ctx.JSON(http.StatusOK, &apiTags)
}

// GetAnnotatedTag get the tag of a repository.
func GetAnnotatedTag(ctx *context.APIContext) {
	sha := ctx.PathParam("sha")
	if len(sha) == 0 {
		ctx.APIError(http.StatusBadRequest, "SHA not provided")
		return
	}

	tag, err := ctx.Repo.GitRepo.GetAnnotatedTag(ctx, sha)
	if err != nil {
		ctx.APIError(http.StatusBadRequest, err.Error())
		return
	}

	commit, err := ctx.Repo.GitRepo.GetTagCommit(ctx, tag.Name)
	if err != nil {
		ctx.APIError(http.StatusBadRequest, err.Error())
		return
	}
	ctx.JSON(http.StatusOK, convert.ToAnnotatedTag(ctx, ctx.Repo.Repository, tag, commit))
}

// GetTag get the tag of a repository
func GetTag(ctx *context.APIContext) {
	tagName := ctx.PathParam("*")

	tag, err := ctx.Repo.GitRepo.GetTag(ctx, tagName)
	if err != nil {
		ctx.APIErrorNotFound("tag doesn't exist: " + tagName)
		return
	}
	ctx.JSON(http.StatusOK, convert.ToTag(ctx.Repo.Repository, tag))
}

// CreateTag create a new git tag in a repository
func CreateTag(ctx *context.APIContext) {
	form := web.GetForm[*api.CreateTagOption](ctx)

	// If target is not provided use default branch
	if len(form.Target) == 0 {
		form.Target = ctx.Repo.Repository.DefaultBranch
	}

	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, form.Target)
	if err != nil {
		ctx.APIError(http.StatusNotFound, fmt.Sprintf("target not found: %v", err))
		return
	}

	if err := repo_service.CreateNewTag(ctx, ctx.Doer, ctx.Repo.Repository, commit.ID.String(), form.TagName, form.Message); err != nil {
		if repo_service.IsErrTagAlreadyExists(err) {
			ctx.APIError(http.StatusConflict, err.Error())
			return
		}
		if repo_service.IsErrProtectedTagName(err) {
			ctx.APIError(http.StatusUnprocessableEntity, "user not allowed to create protected tag")
			return
		}

		ctx.APIErrorInternal(err)
		return
	}

	tag, err := ctx.Repo.GitRepo.GetTag(ctx, form.TagName)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	ctx.JSON(http.StatusCreated, convert.ToTag(ctx.Repo.Repository, tag))
}

// DeleteTag delete a specific tag of in a repository by name
func DeleteTag(ctx *context.APIContext) {
	tagName := ctx.PathParam("*")

	if err := repo_service.DeleteTagByName(ctx, ctx.Repo.Repository, tagName, ctx.Doer); err != nil {
		if git.IsErrNotExist(err) {
			ctx.APIErrorNotFound()
			return
		}
		if errors.Is(err, repo_service.ErrPaperRevisionImmutable) {
			ctx.APIError(http.StatusConflict, "a tag attached to a paper revision cannot be deleted directly")
			return
		}
		if repo_service.IsErrProtectedTagName(err) {
			ctx.APIError(http.StatusUnprocessableEntity, "user not allowed to delete protected tag")
			return
		}
		ctx.APIErrorInternal(err)
		return
	}

	ctx.Status(http.StatusNoContent)
}
