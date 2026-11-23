// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package web

import (
	"html/template"
	"net/http"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

func swaggerJsonServe(ctx *context.Context, file string) {
	buf, err := templates.AssetFS().ReadFile(file)
	if err != nil {
		ctx.HTTPError(http.StatusInternalServerError, "unable to read api json file: "+file)
		return
	}
	r := strings.NewReplacer(
		"0.0.0+OURFRUIT-API-APP-VERSION", template.JSEscapeString(setting.AppVer),
		"/OURFRUIT-API-APP-SUBURL/", template.JSEscapeString(setting.AppSubURL)+"/",
	)
	ctx.Resp.Header().Set("Content-Type", "application/json")
	_, _ = r.WriteString(ctx.Resp, util.UnsafeBytesToString(buf))
}

func SwaggerV1Json(ctx *context.Context) {
	swaggerJsonServe(ctx, "swagger/v1-swagger.generated.json")
}

func OpenAPI3Json(ctx *context.Context) {
	swaggerJsonServe(ctx, "swagger/v1-openapi3.generated.json")
}
