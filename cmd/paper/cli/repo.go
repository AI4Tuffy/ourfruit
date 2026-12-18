// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"encoding/base64"
	"net/url"
	"os"

	"github.com/AI4Tuffy/ourfruit/modules/process"

	"github.com/urfave/cli/v3"
)

func NewRepoCommand() *cli.Command {
	return newGroup("repo", "Work with repositories / 管理仓库", &cli.Command{
		Name:      "clone",
		Usage:     "Clone a repository with Git over HTTP(S) / 使用 Git 通过 HTTP(S) 克隆仓库",
		ArgsUsage: "<owner/repo> [directory]",
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			remote := c.BaseURL + "/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + ".git"
			dir := cmd.Args().Get(1)
			if dir == "" {
				dir = repo
			}
			git := c.remoteGit(ctx, remote, "clone", "--", remote, dir)
			git.Stdin = os.Stdin
			git.Stdout, git.Stderr = cmd.Root().ErrWriter, cmd.Root().ErrWriter
			if err := git.Run(); err != nil {
				return nil, "", &CLIError{Code: "clone_failed", Message: "Git clone failed / 克隆失败  " + err.Error(), Exit: ExitError}
			}
			return map[string]string{"url": remote, "directory": dir}, dir, nil
		}),
	})
}

func (c *Client) remoteGit(ctx context.Context, remote string, command ...string) *process.Cmd {
	args := []string{"-c", "http.followRedirects=false"}
	if c.Token != "" {
		args = append(args, "--config-env=http."+remote+".extraHeader=OURFRUIT_GIT_HEADER")
	}
	git := process.CommandContext(ctx, "git", append(args, command...)...)
	git.Env = append(os.Environ(), "OURFRUIT_TOKEN=")
	if c.Token != "" {
		header := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("ourfruit:"+c.Token))
		git.Env = append(git.Env, "OURFRUIT_GIT_HEADER="+header, "GIT_TERMINAL_PROMPT=0")
	}
	return git
}
