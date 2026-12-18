// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

func newBookmarkCommand() *cli.Command {
	return &cli.Command{
		Name:  "bookmark",
		Usage: "Manage private bookmarks and reading progress / 管理私人收藏与阅读进度",
		Commands: []*cli.Command{
			{
				Name:  "list",
				Usage: "List saved papers / 查看收藏",
				Flags: pageFlags(),
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					c, err := clientFromCmd(ctx, cmd)
					if err != nil {
						return nil, "", err
					}
					var bookmarks []api.PaperBookmark
					if err = c.doJSON(ctx, http.MethodGet, "/api/v1/user/bookmarks?"+pageQuery(cmd).Encode(), nil, &bookmarks); err != nil {
						return nil, "", err
					}
					lines := make([]string, 0, len(bookmarks))
					for _, b := range bookmarks {
						lines = append(lines, fmt.Sprintf("%s\t%d/%d\t%s", b.Repository, b.LastReadVersion, b.LatestVersion, b.Collection))
					}
					return bookmarks, strings.Join(lines, "\n"), nil
				}),
			},
			{
				Name: "save", Usage: "Save a bookmark / 收藏论文", ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "collection", Usage: "Collection name / 收藏分组"},
					&cli.StringFlag{Name: "version", Usage: "Last version read, e.g. v1 / 已读版本，例如 v1"},
				},
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					opt := api.PaperBookmarkOption{Collection: cmd.String("collection")}
					if version := cmd.String("version"); version != "" {
						rev, err := c.resolveVersion(ctx, owner, repo, version)
						if err != nil {
							return nil, "", err
						}
						opt.Revision = rev.ID
					}
					err := c.doJSON(ctx, http.MethodPut, repoPath(owner, repo)+"/paper/bookmark", opt, nil)
					return nil, "Saved / 已收藏  " + owner + "/" + repo, err
				}),
			},
			{
				Name: "remove", Usage: "Remove a bookmark / 取消收藏", ArgsUsage: "<owner/repo>",
				Action: repoAction(func(ctx context.Context, _ *cli.Command, c *Client, owner, repo string) (any, string, error) {
					err := c.doJSON(ctx, http.MethodDelete, repoPath(owner, repo)+"/paper/bookmark", nil, nil)
					return nil, "Removed / 已取消收藏  " + owner + "/" + repo, err
				}),
			},
		},
	}
}

func newRecordsCommand(name, usage string) *cli.Command {
	flags := append(pageFlags(), &cli.StringFlag{Name: "version", Usage: "Published version (defaults to latest) / 已发布的版本号，默认最新"})
	if name == "attestations" {
		flags = append(flags, &cli.StringFlag{Name: "verdict", Usage: "Filter by verdict / 按结论筛选 (reproduced, challenged, falsified)"})
	}
	return &cli.Command{
		Name: name, Usage: usage, ArgsUsage: "<owner/repo>", Flags: flags,
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			q := pageQuery(cmd)
			if version := cmd.String("version"); version != "" {
				rev, err := c.resolveVersion(ctx, owner, repo, version)
				if err != nil {
					return nil, "", err
				}
				q.Set("revision", strconv.FormatInt(rev.ID, 10))
			}
			if name == "attestations" && cmd.String("verdict") != "" {
				q.Set("verdict", cmd.String("verdict"))
			}
			endpoint := repoPath(owner, repo) + "/paper/" + name + "?" + q.Encode()
			var lines []string
			if name == "citations" {
				var refs []api.PaperReference
				if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &refs); err != nil {
					return nil, "", err
				}
				for _, ref := range refs {
					lines = append(lines, fmt.Sprintf("%s\trepo=%d\trevision=%d", ref.Relation, ref.RepoID, ref.Revision))
				}
				return refs, strings.Join(lines, "\n"), nil
			}
			var signals []api.PaperSignal
			if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &signals); err != nil {
				return nil, "", err
			}
			for _, signal := range signals {
				lines = append(lines, strings.TrimSpace(fmt.Sprintf("user=%d\t%s\t%s\t%s", signal.UserID, signal.Verdict, signal.Summary, signal.EvidenceURL)))
			}
			return signals, strings.Join(lines, "\n"), nil
		}),
	}
}
