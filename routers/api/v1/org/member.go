// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package org

import (
	"net/http"
	"net/url"

	"github.com/AI4Tuffy/ourfruit/models/organization"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/user"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/utils"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/convert"
	org_service "github.com/AI4Tuffy/ourfruit/services/org"
)

// listMembers list an organization's members
func listMembers(ctx *context.APIContext, isMember bool) {
	listOptions := utils.GetListOptions(ctx)
	opts := &organization.FindOrgMembersOpts{
		Doer:         ctx.Doer,
		IsDoerMember: isMember,
		OrgID:        ctx.Org.Organization.ID,
		ListOptions:  listOptions,
	}

	count, err := organization.CountOrgMembers(ctx, opts)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	members, _, err := organization.FindOrgMembers(ctx, opts)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	apiMembers := make([]*api.User, len(members))
	for i, member := range members {
		apiMembers[i] = convert.ToUser(ctx, member, ctx.Doer)
	}

	ctx.SetLinkHeader(count, listOptions.PageSize)
	ctx.SetTotalCountHeader(count)
	ctx.JSON(http.StatusOK, apiMembers)
}

// ListMembers list an organization's members
func ListMembers(ctx *context.APIContext) {
	var (
		isMember bool
		err      error
	)

	if user_model.DoerCanViewPrivate(ctx.Doer) {
		isMember, err = ctx.Org.Organization.IsOrgMember(ctx, ctx.Doer.ID)
		if err != nil {
			ctx.APIErrorInternal(err)
			return
		}
	}
	listMembers(ctx, isMember)
}

// IsMember check if a user is a member of an organization
func IsMember(ctx *context.APIContext) {
	userToCheck := user.GetContextUserByPathParam(ctx)
	if ctx.Written() {
		return
	}
	if user_model.DoerCanViewPrivate(ctx.Doer) {
		userIsMember, err := ctx.Org.Organization.IsOrgMember(ctx, ctx.Doer.ID)
		if err != nil {
			ctx.APIErrorInternal(err)
			return
		} else if userIsMember || ctx.Doer.IsAdmin {
			userToCheckIsMember, err := ctx.Org.Organization.IsOrgMember(ctx, userToCheck.ID)
			if err != nil {
				ctx.APIErrorInternal(err)
			} else if userToCheckIsMember {
				ctx.Status(http.StatusNoContent)
			} else {
				ctx.APIErrorNotFound()
			}
			return
		} else if ctx.Doer.ID == userToCheck.ID {
			ctx.APIErrorNotFound()
			return
		}
	}

	redirectURL := setting.AppSubURL + "/api/v1/orgs/" + url.PathEscape(ctx.Org.Organization.Name) + "/public_members/" + url.PathEscape(userToCheck.Name)
	ctx.Redirect(redirectURL)
}

// DeleteMember remove a member from an organization
func DeleteMember(ctx *context.APIContext) {
	member := user.GetContextUserByPathParam(ctx)
	if ctx.Written() {
		return
	}
	if err := org_service.RemoveOrgUser(ctx, ctx.Org.Organization, member); err != nil {
		ctx.APIErrorInternal(err)
	}
	ctx.Status(http.StatusNoContent)
}
