// Copyright 2015 The Gogs Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package admin

import (
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/repo"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

// CreateRepo api for creating a repository
func CreateRepo(ctx *context.APIContext) {
	form := web.GetForm[*api.CreateRepoOption](ctx)

	repo.CreateUserRepo(ctx, ctx.ContextUser, *form)
}
