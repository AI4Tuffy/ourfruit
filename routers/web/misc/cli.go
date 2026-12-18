// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package misc

import (
	"bytes"
	"embed"
	"net/http"
	"slices"
	"strings"
	"text/template"

	"github.com/AI4Tuffy/ourfruit/modules/clirelease"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

type cliPlatform struct {
	Name   string
	Assets []api.CLIAsset
}

//go:embed install.*.tmpl
var installerTemplates embed.FS

var installers = template.Must(template.ParseFS(installerTemplates, "install.*.tmpl"))

func cliBaseURL(ctx *context.Context) string {
	// Both shells accept single-quoted URLs. PowerShell also recognizes smart quotes.
	return strings.NewReplacer("'", "%27", "‘", "%E2%80%98", "’", "%E2%80%99", "‚", "%E2%80%9A", "‛", "%E2%80%9B").Replace(httplib.GuessCurrentAppURL(ctx))
}

func CLIInstaller(ctx *context.Context) {
	release, err := clirelease.Latest(cliBaseURL(ctx))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if release.Version == "" {
		ctx.NotFound()
		return
	}
	var script bytes.Buffer
	if err := installers.ExecuteTemplate(&script, "install."+ctx.PathParam("shell")+".tmpl", release); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Resp.Header().Set("Cache-Control", "no-store")
	ctx.PlainTextBytes(http.StatusOK, script.Bytes())
}

func CLI(ctx *context.Context) {
	base := cliBaseURL(ctx)
	release, err := clirelease.Latest(base)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Title"] = ctx.Tr("cli.nav")
	ctx.Data["PageIsCLI"] = true
	ctx.Data["CLIOAuth"] = setting.OAuth2.Enabled && slices.Contains(setting.OAuth2.DefaultApplications, "ourfruit-cli")
	ctx.Data["DocsTopic"] = "paper-cli"
	site := strings.TrimSuffix(base, "/")
	ctx.Data["CLISite"] = site
	ctx.Data["CLIIsDefaultSite"] = site == api.DefaultCLISite
	ctx.Data["CLIWindows"] = strings.Contains(ctx.Req.UserAgent(), "Windows")
	if release.Version != "" {
		var platforms []cliPlatform
		for _, os := range []struct{ key, label string }{{"darwin", "macOS"}, {"windows", "Windows"}, {"linux", "Linux"}} {
			platform := cliPlatform{Name: os.label}
			for _, asset := range release.Assets {
				if asset.OS == os.key {
					platform.Assets = append(platform.Assets, asset)
				}
			}
			if len(platform.Assets) > 0 {
				platforms = append(platforms, platform)
			}
		}
		ctx.Data["CLIRelease"] = release
		ctx.Data["CLIPlatforms"] = platforms
	}
	ctx.HTML(http.StatusOK, "cli")
}
