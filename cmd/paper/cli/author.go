// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

func NewAuthorCommand() *cli.Command {
	var commands []*cli.Command
	for _, action := range []struct{ name, args, help string }{
		{"list", "", "List draft authors / 列出工作稿作者"},
		{"invitations", "", "List my pending invitations / 查看收到的合著邀请"},
		{"invite", "<@login>", "Invite a co-author / 邀请合著者"},
		{"accept", "", "Accept my invitation / 接受合著邀请"},
		{"decline", "", "Decline my invitation / 拒绝合著邀请"},
		{"leave", "", "Leave the byline / 退出署名"},
		{"remove", "<@login>", "Remove an author or cancel an invitation / 移除作者或撤销邀请"},
		{"up", "<@login>", "Move an author up / 上移署名"},
		{"down", "<@login>", "Move an author down / 下移署名"},
	} {
		cmd := &cli.Command{Name: action.name, Usage: action.help, ArgsUsage: action.args, Action: wrapAction(authorAction)}
		if action.name != "invitations" {
			cmd.Flags = append(cmd.Flags, &cli.StringFlag{Name: "repo", Usage: "owner/repo (defaults to current directory) / 论文仓库，默认从当前目录识别"})
		}
		if action.name == "list" || action.name == "invitations" {
			cmd.Flags = append(cmd.Flags, pageFlags()...)
		}
		commands = append(commands, cmd)
	}
	return newGroup("author", "Manage authors and invitations / 管理署名与合著邀请", commands...)
}

func authorAction(ctx context.Context, cmd *cli.Command) (any, string, error) {
	c, err := clientFromCmd(ctx, cmd)
	if err != nil {
		return nil, "", err
	}
	var lines []string
	if cmd.Name == "invitations" {
		var rows []api.PaperInvitation
		if err = c.doJSON(ctx, http.MethodGet, "/api/v1/user/paper-invitations?"+pageQuery(cmd).Encode(), nil, &rows); err != nil {
			return nil, "", err
		}
		for _, r := range rows {
			lines = append(lines, r.Repository)
		}
		if len(lines) == 0 {
			lines = append(lines, "No pending invitations / 暂无待处理的邀请")
		}
		return rows, strings.Join(lines, "\n"), nil
	}
	var owner, repo string
	if spec := cmd.String("repo"); spec != "" {
		owner, repo, err = parseOwnerRepo(spec)
	} else {
		owner, repo, err = currentRepo(ctx, c)
	}
	if err != nil {
		return nil, "", err
	}
	endpoint := repoPath(owner, repo) + "/paper/authors"
	if cmd.Name == "list" {
		var rows []api.PaperAuthor
		if err = c.doJSON(ctx, http.MethodGet, endpoint+"?"+pageQuery(cmd).Encode(), nil, &rows); err != nil {
			return nil, "", err
		}
		for _, r := range rows {
			label := ""
			if !r.Accepted {
				label = "  (pending / 待确认)"
			}
			lines = append(lines, fmt.Sprintf("@%s  %s%s", r.Login, r.Name, label))
		}
		return rows, strings.Join(lines, "\n"), nil
	}
	opt := api.PaperAuthorOption{Action: cmd.Name}
	if cmd.ArgsUsage != "" {
		login, err := requireSingleArg(cmd, "login")
		if err != nil {
			return nil, "", err
		}
		opt.Login = strings.TrimPrefix(login, "@")
	}
	if err = c.doJSON(ctx, http.MethodPost, endpoint, opt, nil); err != nil {
		return nil, "", err
	}
	return nil, "Updated / 已更新  " + owner + "/" + repo, nil
}
