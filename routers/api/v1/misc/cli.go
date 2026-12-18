// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package misc

import (
	"errors"
	"io/fs"
	"net/http"
	"slices"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/modules/clirelease"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

func CLI(ctx *context.APIContext) {
	base := httplib.GuessCurrentAppURL(ctx)
	release, err := clirelease.Latest(base)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	info := api.CLIInfo{NoReplyAddress: setting.Service.NoReplyAddress, Name: "ourfruit CLI", Command: "ourfruit", APIVersion: "v1", ServerVersion: setting.AppVer, HTMLURL: base + "-/cli", DocumentationURL: base + "-/docs/paper-cli"}
	if setting.OAuth2.Enabled && slices.Contains(setting.OAuth2.DefaultApplications, "ourfruit-cli") {
		info.OAuthClientID = auth_model.OurfruitCLIClientID
	}
	if release.Version != "" {
		info.LatestReleaseURL = base + "api/v1/cli/releases/latest"
	}
	ctx.JSON(http.StatusOK, info)
}

func CLIRelease(ctx *context.APIContext) {
	release, err := clirelease.Latest(httplib.GuessCurrentAppURL(ctx))
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	if version := ctx.PathParam("version"); release.Version == "" || (version != "latest" && version != release.Version) {
		ctx.APIErrorNotFound()
		return
	}
	name := ctx.PathParam("asset")
	if name == "" {
		ctx.JSON(http.StatusOK, release)
		return
	}
	file, err := clirelease.Open(release, name)
	if errors.Is(err, fs.ErrNotExist) {
		ctx.APIErrorNotFound()
		return
	}
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}
	defer file.Close()
	contentType := "application/zip"
	if name == clirelease.Checksums {
		contentType = "text/plain; charset=utf-8"
	}
	ctx.ServeContent(file, httplib.ServeHeaderOptions{Filename: name, ContentType: contentType, ContentDisposition: httplib.ContentDispositionAttachment})
}
