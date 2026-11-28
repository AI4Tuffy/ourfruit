// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package misc

import (
	"net/http"

	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

// Version shows the version of the Gitea server
func Version(ctx *context.APIContext) {
	ctx.JSON(http.StatusOK, &structs.ServerVersion{Version: setting.AppVer})
}
