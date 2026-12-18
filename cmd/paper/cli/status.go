// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

type versionInfo struct {
	Version     string `json:"version"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	Latest      string `json:"latest,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
}

func newVersionCommand(version string) *cli.Command {
	return &cli.Command{
		Name:  "version",
		Usage: "Show the installed version / 显示客户端版本",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "check", Usage: "Compare with the version offered by this site / 查看本站提供的版本"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			v := versionInfo{Version: version, OS: runtime.GOOS, Arch: runtime.GOARCH}
			text := fmt.Sprintf("ourfruit CLI %s (%s/%s)", v.Version, v.OS, v.Arch)
			if cmd.Bool("check") {
				c, err := clientFromCmd(ctx, cmd)
				if err != nil {
					return nil, "", err
				}
				var release api.CLIRelease
				if err := c.doJSON(ctx, http.MethodGet, "/api/v1/cli/releases/latest", nil, &release); err != nil {
					return nil, "", err
				}
				v.Latest, v.DownloadURL = release.Version, release.HTMLURL
				text += fmt.Sprintf("\nAvailable / 本站版本  %s  %s", v.Latest, v.DownloadURL)
			}
			return v, text, nil
		}),
	}
}

type statusInfo struct {
	URL           string   `json:"url"`
	ServerVersion string   `json:"server_version"`
	Authenticated bool     `json:"authenticated"`
	Login         string   `json:"login,omitempty"`
	Scopes        []string `json:"scopes,omitempty"`
}

func newStatusCommand() *cli.Command {
	return &cli.Command{
		Name:  "status",
		Usage: "Check the site, account and token scopes / 检查站点、账号和令牌权限",
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			c, err := clientFromCmd(ctx, cmd)
			if err != nil {
				return nil, "", err
			}
			var server api.ServerVersion
			if err := c.doJSON(ctx, http.MethodGet, "/api/v1/version", nil, &server); err != nil {
				return nil, "", err
			}
			if server.Version == "" {
				return nil, "", &CLIError{Code: "invalid_response", Message: "Missing server version / 站点未返回版本号", Exit: ExitError}
			}
			status := statusInfo{URL: c.BaseURL, ServerVersion: server.Version}
			text := fmt.Sprintf("%s  (ourfruit %s)", c.BaseURL, server.Version)
			if c.Token == "" {
				return status, text + "\nGuest / 访客", nil
			}
			if c.OAuth {
				var me api.User
				if err := c.doJSON(ctx, http.MethodGet, "/api/v1/user", nil, &me); err != nil {
					return nil, "", err
				}
				status.Authenticated, status.Login, status.Scopes = true, me.UserName, c.Scopes
				return status, text + "\n@" + status.Login + "  OAuth  " + strings.Join(status.Scopes, ", "), nil
			}
			var token api.CurrentAccessToken
			if err := c.doJSON(ctx, http.MethodGet, "/api/v1/token", nil, &token); err != nil {
				return nil, "", err
			}
			if token.User == nil || token.User.Login == "" {
				return nil, "", &CLIError{Code: "invalid_response", Message: "Missing account / 站点未返回账号", Exit: ExitError}
			}
			status.Authenticated, status.Login, status.Scopes = true, token.User.Login, token.Scopes
			return status, text + "\n@" + status.Login + "  " + strings.Join(status.Scopes, ", "), nil
		}),
	}
}
