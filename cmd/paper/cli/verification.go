// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

func newSignalCommand(attest bool) *cli.Command {
	name, path, usage := "endorse", "endorsements", "Endorse an immutable paper version / 认可指定版本"
	flags := []cli.Flag{
		&cli.StringFlag{Name: "version", Required: true, Usage: "Published version (v1, v2, ...) / 已发布的版本号"},
		&cli.StringFlag{Name: "summary", Usage: "Reason for this record / 记录理由"},
		&cli.BoolFlag{Name: "withdraw", Usage: "Withdraw your current record for this version / 撤下自己对该版本的记录"},
	}
	if attest {
		name, path, usage = "attest", "attestations", "Record reproduction or challenge evidence / 提交复现、质疑或反证报告"
		flags = append(flags,
			&cli.BoolFlag{Name: "coauthor", Usage: "Disclose that you coauthored this version / 披露共同作者身份"},
			&cli.StringFlag{Name: "verdict", Usage: "reproduced, challenged, or falsified / 复现、质疑或反证"},
			&cli.StringFlag{Name: "evidence", Usage: "Evidence URL / 证据链接"},
			&cli.Int64Flag{Name: "discussion", Usage: "Anchored discussion ID / 关联讨论的 ID"},
		)
	}
	return &cli.Command{Name: name, Usage: usage, ArgsUsage: "<owner/repo>", Flags: flags, Action: repoAction(func(ctx context.Context, cmd *cli.Command, client *Client, owner, repo string) (any, string, error) {
		rev, err := client.resolveVersion(ctx, owner, repo, cmd.String("version"))
		if err != nil {
			return nil, "", err
		}
		endpoint := repoPath(owner, repo) + "/paper"
		if cmd.Bool("withdraw") {
			if slices.ContainsFunc([]string{"summary", "verdict", "coauthor", "evidence", "discussion"}, cmd.IsSet) {
				return nil, "", &CLIError{Code: "invalid_argument", Message: "--withdraw accepts only --version / 撤下记录时只需指定版本", Exit: ExitUsage}
			}
			err := client.doJSON(ctx, http.MethodDelete, fmt.Sprintf("%s/revisions/%d/%s/mine", endpoint, rev.ID, path), nil, nil)
			return nil, "Record withdrawn / 已撤下记录", err
		}
		if strings.TrimSpace(cmd.String("summary")) == "" || attest && cmd.String("verdict") == "" {
			return nil, "", &CLIError{Code: "missing_arg", Message: "Provide --summary and, for attestations, --verdict / 请填写理由，核验报告还需指定结论", Exit: ExitUsage}
		}
		opt := api.PaperSignalOption{Revision: rev.ID, Summary: cmd.String("summary")}
		if attest {
			opt.DeclaredCoauthor = cmd.Bool("coauthor")
			opt.Verdict = cmd.String("verdict")
			opt.EvidenceURL = cmd.String("evidence")
			opt.DiscussionID = cmd.Int64("discussion")
		}
		var out api.PaperSignal
		err = client.doJSON(ctx, http.MethodPost, endpoint+"/"+path, opt, &out)
		return &out, fmt.Sprintf("%s · %s · %s", rev.Version, out.Verdict, out.Summary), err
	})}
}

func newFeedCommand() *cli.Command {
	return &cli.Command{Name: "feed", Usage: "Discover public published papers / 查找公开发表的论文", Flags: append(pageFlags(),
		&cli.StringFlag{Name: "view", Value: "latest", Usage: "latest, materials, or challenges / 最新、带材料或有质疑"},
		&cli.StringFlag{Name: "min-evidence", Value: "L0", Usage: "L0, L1, or L2 / 最低材料等级"},
		&cli.StringFlag{Name: "query", Aliases: []string{"q"}, Usage: "Search keywords / 搜索关键词"},
	), Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		client, err := clientFromCmd(ctx, cmd)
		if err != nil {
			return nil, "", err
		}
		q := pageQuery(cmd)
		q.Set("view", cmd.String("view"))
		q.Set("min_evidence", cmd.String("min-evidence"))
		if keyword := strings.TrimSpace(cmd.String("query")); keyword != "" {
			q.Set("q", keyword)
		}
		var out api.SearchResults
		if err = client.doJSON(ctx, http.MethodGet, "/api/v1/repos/search?"+q.Encode(), nil, &out); err != nil {
			return nil, "", err
		}
		if len(out.Data) == 0 {
			return []*api.Repository{}, "No public papers found / 未找到公开论文", nil
		}
		lines := make([]string, 0, len(out.Data))
		for _, repo := range out.Data {
			lines = append(lines, repo.FullName)
		}
		return out.Data, strings.Join(lines, "\n"), nil
	})}
}

func newPRReviewCommand() *cli.Command {
	return &cli.Command{Name: "review", Usage: "Review a same-repository revision request / 审阅同仓修订请求", ArgsUsage: "<owner/repo> <index>", Flags: []cli.Flag{
		&cli.StringFlag{Name: "event", Value: "COMMENT", Usage: "COMMENT, APPROVED, or REQUEST_CHANGES / 评论、批准或要求修改"},
		&cli.StringFlag{Name: "body", Required: true, Usage: "Review text / 审阅正文"},
		&cli.StringFlag{Name: "commit", Usage: "Reviewed commit SHA / 审阅的提交 SHA"},
	}, Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
		idx, err := requireIndexArg(cmd)
		if err != nil {
			return nil, "", err
		}
		opt := api.CreatePullReviewOptions{Event: api.ReviewStateType(strings.ToUpper(cmd.String("event"))), Body: cmd.String("body"), CommitID: cmd.String("commit")}
		var out api.PullReview
		err = c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/reviews", repoPath(owner, repo), idx), opt, &out)
		return &out, out.HTMLURL, err
	})}
}
