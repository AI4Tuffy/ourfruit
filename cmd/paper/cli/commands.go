// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/json"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

func NewApp(version string) *cli.Command {
	paper, tools, repo := NewCommand(), NewCLICommand(version), NewRepoCommand()
	paper.Flags, tools.Flags, repo.Flags = nil, nil, nil
	auth, authors := NewAuthCommand(), NewAuthorCommand()
	auth.Flags, authors.Flags = nil, nil
	app := newGroup("ourfruit", "ourfruit CLI", tools, paper, repo, auth, authors, newInitCommand(), newPreviewCommand(), newSubmitCommand(), newSyncCommand(), newWorkspacePublish(), newInstallCommand(), newUninstallCommand())
	app.Version = version
	app.EnableShellCompletion = true
	return app
}

func NewCLICommand(version string) *cli.Command {
	return newGroup("cli", "Check the connection and client version / 检查连接和客户端版本", newStatusCommand(), newVersionCommand(version))
}

func NewCommand() *cli.Command {
	return newGroup("paper", "Find, read and publish papers on ourfruit / 在 ourfruit 查找、阅读和发布论文",
		newCreateCommand(),
		newGetCommand(),
		newSourceCommand(),
		newUpdateCommand(),
		newRevisionsCommand(),
		newPublishCommand(),
		newCiteCommand(),
		newPDFCommand(),
		newStarCommand(),
		newFeedCommand(),
		newBookmarkCommand(),
		newRecordsCommand("citations", "List cited papers / 列出引用的论文"),
		newRecordsCommand("attestations", "List verification reports / 列出核验报告"),
		newRecordsCommand("endorsements", "List endorsements / 列出认可记录"),
		newSignalCommand(false),
		newSignalCommand(true),
		newDiscussionCommand(),
		newPRCommand(),
		newBuildCommand(),
	)
}

func newGroup(name, usage string, commands ...*cli.Command) *cli.Command {
	app := &cli.Command{
		Name:           name,
		Usage:          usage,
		Commands:       commands,
		ArgValidator:   validateArguments,
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:        "url",
				Usage:       "ourfruit instance base URL / ourfruit 站点地址",
				DefaultText: "saved site / 已保存的站点, " + api.DefaultCLISite,
				Sources:     cli.EnvVars("OURFRUIT_URL"),
			},
			&cli.StringFlag{
				Name:    "token",
				Usage:   "ourfruit personal access token / 个人访问令牌",
				Sources: cli.EnvVars("OURFRUIT_TOKEN"),
			},
			&cli.BoolFlag{
				Name:  "json",
				Usage: "Emit machine-readable JSON output / 输出 JSON",
			},
			&cli.DurationFlag{
				Name:  "timeout",
				Value: 30 * time.Second,
				Usage: "HTTP request timeout / HTTP 请求超时",
			},
		},
	}
	_ = app.Walk(func(cmd *cli.Command) error {
		cmd.OnUsageError = func(_ context.Context, c *cli.Command, err error, _ bool) error {
			return commandError(c, &CLIError{Code: "invalid_argument", Message: err.Error(), Exit: ExitUsage})
		}
		return nil
	})
	return app
}

func validateArguments(_ context.Context, cmd *cli.Command) error {
	if cmd.Name == "help" || cmd.Name == "completion" {
		return nil
	}
	if cmd.NArg() > len(strings.Fields(cmd.ArgsUsage)) {
		return commandError(cmd, &CLIError{Code: "invalid_argument", Message: "Unknown command or extra argument / 命令不存在或参数过多", Exit: ExitUsage})
	}
	for _, key := range []string{"page", "limit", "revision", "pr", "discussion"} {
		if cmd.IsSet(key) && cmd.Int64(key) < 1 {
			return commandError(cmd, &CLIError{Code: "invalid_argument", Message: "--" + key + " must be positive / 请输入正整数", Exit: ExitUsage})
		}
	}
	for _, key := range []string{"timeout", "wait-timeout", "interval"} {
		if cmd.IsSet(key) && cmd.Duration(key) <= 0 {
			return commandError(cmd, &CLIError{Code: "invalid_argument", Message: "--" + key + " must be positive / 请输入正时长", Exit: ExitUsage})
		}
	}
	return nil
}

func commandError(cmd *cli.Command, err error) error {
	var cliErr *CLIError
	if errors.Is(err, context.Canceled) {
		cliErr = &CLIError{Code: "canceled", Message: "Canceled / 已取消", Exit: ExitError}
	} else if !errors.As(err, &cliErr) {
		cliErr = &CLIError{Code: "error", Message: err.Error(), Exit: ExitError}
	}
	if cmd.Bool("json") {
		if err := writeJSON(cmd.Root().Writer, map[string]any{"error": cliErr}); err != nil {
			return err
		}
		return silentExitError{code: cliErr.ExitCode()}
	}
	return cliErr
}

func wrapAction(fn func(context.Context, *cli.Command) (any, string, error)) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		out, text, err := fn(ctx, cmd)
		jsonMode := cmd.Bool("json")
		w := cmd.Root().Writer
		if w == nil {
			w = os.Stdout
		}
		if err != nil {
			return commandError(cmd, err)
		}
		if jsonMode {
			if out == nil {
				out = map[string]any{"ok": true}
			}
			return writeJSON(w, out)
		}
		if text != "" {
			_, _ = fmt.Fprintln(w, text)
		}
		return nil
	}
}

func writeJSON(w io.Writer, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(append(raw, '\n'))
	return err
}

func clientFromCmd(ctx context.Context, cmd *cli.Command) (*Client, error) {
	return sessionClient(ctx, cmd)
}

func pageFlags() []cli.Flag {
	return []cli.Flag{
		&cli.Int64Flag{Name: "page", Value: 1, Usage: "Page number / 页码"},
		&cli.Int64Flag{Name: "limit", DefaultText: "site default / 站点默认值", Usage: "Items per page / 每页条数"},
	}
}

func pageQuery(cmd *cli.Command) url.Values {
	q := url.Values{"page": {strconv.FormatInt(cmd.Int64("page"), 10)}}
	if limit := cmd.Int64("limit"); limit > 0 {
		q.Set("limit", strconv.FormatInt(limit, 10))
	}
	return q
}

func selectionFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "version", Usage: "Published version (v1, v2, …) / 已发布的版本号"},
		&cli.Int64Flag{Name: "revision", Usage: "Published revision ID / 已发布的修订 ID"},
		&cli.StringFlag{Name: "commit", Usage: "Full commit SHA / 完整提交 SHA"},
		&cli.BoolFlag{Name: "draft", Usage: "Use the working draft / 使用工作稿"},
	}
}

func resolveSelection(ctx context.Context, c *Client, owner, repo string, cmd *cli.Command) (string, error) {
	version := cmd.String("version")
	revision := cmd.Int64("revision")
	commit := cmd.String("commit")
	draft := cmd.Bool("draft")
	query, err := buildSnapshotQuery(version, revision, commit, draft)
	if err != nil {
		return "", err
	}
	if version != "" {
		rev, err := c.resolveVersion(ctx, owner, repo, version)
		if err != nil {
			return "", err
		}
		return "?revision=" + strconv.FormatInt(rev.ID, 10), nil
	}
	return query, nil
}

func requireSingleArg(cmd *cli.Command, name string) (string, error) {
	if cmd.NArg() < 1 {
		return "", &CLIError{Code: "missing_arg", Message: fmt.Sprintf("missing required argument <%s> / 缺少参数", name), Exit: ExitUsage}
	}
	return cmd.Args().Get(0), nil
}

func repoAction(fn func(context.Context, *cli.Command, *Client, string, string) (any, string, error)) cli.ActionFunc {
	return wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		owner, repo, err := requireOwnerRepo(cmd)
		if err != nil {
			return nil, "", err
		}
		c, err := clientFromCmd(ctx, cmd)
		if err != nil {
			return nil, "", err
		}
		return fn(ctx, cmd, c, owner, repo)
	})
}

func requireOwnerRepo(cmd *cli.Command) (string, string, error) {
	raw, err := requireSingleArg(cmd, "owner/repo")
	if err != nil {
		return "", "", err
	}
	return parseOwnerRepo(raw)
}

func requireIndexArg(cmd *cli.Command) (int64, error) {
	if cmd.NArg() <= 1 {
		return 0, &CLIError{Code: "missing_arg", Message: "missing required index argument / 缺少编号", Exit: ExitUsage}
	}
	idx, err := strconv.ParseInt(cmd.Args().Get(1), 10, 64)
	if err != nil || idx <= 0 {
		return 0, &CLIError{Code: "invalid_index", Message: fmt.Sprintf("invalid index %q / 编号无效", cmd.Args().Get(1)), Exit: ExitUsage}
	}
	return idx, nil
}

func newCreateCommand() *cli.Command {
	return &cli.Command{
		Name:      "create",
		Usage:     "Create a paper repository / 创建论文仓库",
		ArgsUsage: "<[owner/]name>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "title", Usage: "Paper title / 论文标题"},
			&cli.StringFlag{Name: "cite", Usage: "Cite owner/repo@vN in the new manuscript / 新稿中引用的版本"},
			&cli.StringFlag{Name: "relation", Value: "extends", Usage: "cites, extends, replicates, or challenges / 引用关系"},
			&cli.StringFlag{Name: "org", Usage: "Organization owner (defaults to authenticated user) / 指定组织，默认使用当前账号"},
			&cli.BoolFlag{Name: "private", Usage: "Create as private repository / 创建私有仓库"},
			&cli.BoolFlag{Name: "legacy", Usage: "Use the old single-file format / 使用旧版单文件格式"},
			&cli.BoolFlag{Name: "no-init", Usage: "Skip initial commit with paper.md / 跳过初始化原稿"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			name, err := requireSingleArg(cmd, "name")
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(ctx, cmd)
			if err != nil {
				return nil, "", err
			}
			org := strings.TrimSpace(cmd.String("org"))
			if strings.Contains(name, "/") {
				var owner string
				owner, name, err = parseOwnerRepo(name)
				if err != nil {
					return nil, "", err
				}
				if org != "" && !strings.EqualFold(org, owner) {
					return nil, "", &CLIError{Code: "invalid_owner", Message: "owner must match --org / 所有者与组织不匹配", Exit: ExitUsage}
				}
				if org == "" {
					var me api.User
					if err := c.doJSON(ctx, http.MethodGet, "/api/v1/user", nil, &me); err != nil {
						return nil, "", err
					}
					if !strings.EqualFold(owner, me.UserName) {
						org = owner
					}
				}
			}
			endpoint := "/api/v1/user/repos"
			if org != "" {
				endpoint = fmt.Sprintf("/api/v1/orgs/%s/repos", url.PathEscape(org))
			}
			payload := map[string]any{
				"name":       name,
				"private":    cmd.Bool("private"),
				"auto_init":  !cmd.Bool("no-init"),
				"multi_file": !cmd.Bool("legacy") && !cmd.Bool("no-init"),
			}
			if cite := cmd.String("cite"); cite != "" {
				payload["cite"] = cite
				payload["relation"] = cmd.String("relation")
			}
			if title := strings.TrimSpace(cmd.String("title")); title != "" {
				payload["paper_title"] = title
			}
			var repo api.Repository
			if err := c.doJSON(ctx, http.MethodPost, endpoint, payload, &repo); err != nil {
				return nil, "", err
			}
			return &repo, fmt.Sprintf("%s (%s)", repo.FullName, repo.HTMLURL), nil
		}),
	}
}

func readSnapshot(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (*api.PaperSnapshot, error) {
	query, err := resolveSelection(ctx, c, owner, repo, cmd)
	if err != nil {
		return nil, err
	}
	var snap api.PaperSnapshot
	if err := c.doJSON(ctx, http.MethodGet, repoPath(owner, repo)+"/paper"+query, nil, &snap); err != nil {
		return nil, err
	}
	if snap.Commit == "" {
		return nil, &CLIError{Code: "invalid_response", Message: "Missing snapshot commit / 快照缺少提交 SHA", Exit: ExitError}
	}
	return &snap, nil
}

func newGetCommand() *cli.Command {
	return &cli.Command{
		Name:      "get",
		Usage:     "Read paper snapshot metadata / 读取论文快照信息",
		ArgsUsage: "<owner/repo>",
		Flags:     selectionFlags(),
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			snap, err := readSnapshot(ctx, cmd, c, owner, repo)
			if err != nil {
				return nil, "", err
			}
			label := "draft / 工作稿"
			if snap.Version != "" {
				label = snap.Version
			}
			description := fmt.Sprintf("%s [%s] (%s)", snap.Title, label, snap.Commit)
			if snap.Lifecycle == "retracted" {
				description += "\nRetracted / 已撤回  " + snap.RetractionReason
			}
			if reports := snap.ReportSummary; reports != nil {
				description += fmt.Sprintf("\nReports: %d reproduction, %d challenge, %d counterevidence (%d affiliated) / 复现 %[1]d，质疑 %[2]d，反证 %[3]d（关联方 %[4]d）", reports.Reproduced, reports.Challenged, reports.Falsified, reports.Affiliated.Total())
			}
			return snap, description, nil
		}),
	}
}

func newRevisionsCommand() *cli.Command {
	return &cli.Command{
		Name:      "revisions",
		Usage:     "List published paper revisions / 列出已发布的版本",
		ArgsUsage: "<owner/repo>",
		Flags:     pageFlags(),
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			var revs []api.PaperRevision
			if err := c.doJSON(ctx, http.MethodGet, repoPath(owner, repo)+"/paper/revisions?"+pageQuery(cmd).Encode(), nil, &revs); err != nil {
				return nil, "", err
			}
			var lines []string
			for _, rev := range revs {
				lines = append(lines, fmt.Sprintf("%s\t%s\t%s", rev.Version, rev.Commit, rev.Title))
			}
			return revs, strings.Join(lines, "\n"), nil
		}),
	}
}

func newPublishCommand() *cli.Command {
	return &cli.Command{
		Name:      "publish",
		Usage:     "Publish the current working draft or reviewed commit / 发布工作稿或审阅过的提交",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "request-id", Usage: "Idempotency key for this commit and title / 同一提交与标题的请求标识"},
			&cli.StringFlag{Name: "commit", Usage: "Commit SHA at default branch HEAD (defaults to current working draft) / 默认分支最新提交的 SHA，默认使用工作稿"},
			&cli.StringFlag{Name: "title", Usage: "Revision summary title / 修订标题"},
		},
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			commit := strings.TrimSpace(cmd.String("commit"))
			title := strings.TrimSpace(cmd.String("title"))
			if commit == "" || title == "" {
				var draft api.PaperSnapshot
				if err := c.doJSON(ctx, http.MethodGet, repoPath(owner, repo)+"/paper?draft=true", nil, &draft); err != nil {
					return nil, "", err
				}
				if commit == "" {
					commit = draft.Commit
				}
				if title == "" {
					title = draft.Title
				}
			}
			if commit == "" || title == "" {
				return nil, "", &CLIError{Code: "missing_arg", Message: "--commit and --title are required / 请提供提交和标题", Exit: ExitUsage}
			}
			return publish(ctx, c, owner, repo, cmd.String("request-id"), commit, title)
		}),
	}
}

func publish(ctx context.Context, c *Client, owner, repo, requestID, commit, title string) (any, string, error) {
	var rev api.PaperRevision
	if err := c.doJSON(ctx, http.MethodPost, repoPath(owner, repo)+"/paper/revisions", api.PublishPaperRevisionOption{
		RequestID: requestID, Commit: commit,
		Title: title,
	}, &rev); err != nil {
		return nil, "", err
	}
	return &rev, fmt.Sprintf("%s (%s)", rev.Version, rev.URL), nil
}

func newCiteCommand() *cli.Command {
	return &cli.Command{
		Name:      "cite",
		Usage:     "Export APA or BibTeX citation for a paper revision / 导出 APA 或 BibTeX 引用",
		ArgsUsage: "<owner/repo>",
		Flags:     append(selectionFlags(), &cli.StringFlag{Name: "format", Value: "all", Usage: "Citation format (apa, bibtex, all) / 引用格式"}),
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			query, err := resolveSelection(ctx, c, owner, repo, cmd)
			if err != nil {
				return nil, "", err
			}
			var cite api.PaperCitation
			if err := c.doJSON(ctx, http.MethodGet, repoPath(owner, repo)+"/paper/citation"+query, nil, &cite); err != nil {
				return nil, "", err
			}
			switch strings.ToLower(cmd.String("format")) {
			case "apa":
				return &cite, cite.APA, nil
			case "bibtex":
				return &cite, cite.BibTeX, nil
			case "all", "":
				if cite.APA != "" {
					return &cite, cite.APA + "\n\n" + cite.BibTeX, nil
				}
				return &cite, cite.BibTeX, nil
			default:
				return nil, "", &CLIError{Code: "invalid_format", Message: "unsupported --format (expected apa, bibtex, or all) / 引用格式无效", Exit: ExitUsage}
			}
		}),
	}
}

func newPDFCommand() *cli.Command {
	return &cli.Command{
		Name:      "pdf",
		Usage:     "Download compiled or committed paper.pdf / 下载编译生成或仓库中的 PDF",
		ArgsUsage: "<owner/repo>",
		Flags:     append(selectionFlags(), &cli.StringFlag{Name: "output", Aliases: []string{"o"}, Value: "paper.pdf", Usage: "Destination file path / 保存路径"}),
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			query, err := resolveSelection(ctx, c, owner, repo, cmd)
			if err != nil {
				return nil, "", err
			}
			outputPath := cmd.String("output")
			n, err := c.downloadTo(ctx, repoPath(owner, repo)+"/paper/pdf"+query, outputPath)
			if err != nil {
				return nil, "", err
			}
			return map[string]any{"file": outputPath, "bytes": n}, fmt.Sprintf("Saved %s (%d bytes) / 已保存", outputPath, n), nil
		}),
	}
}

func newStarCommand() *cli.Command {
	return &cli.Command{
		Name:      "star",
		Usage:     "Star or unstar a paper repository / 添加或取消星标",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "unstar", Usage: "Remove star instead of adding / 取消星标"},
		},
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			method := http.MethodPut
			if cmd.Bool("unstar") {
				method = http.MethodDelete
			}
			if err := c.doJSON(ctx, method, fmt.Sprintf("/api/v1/user/starred/%s/%s", url.PathEscape(owner), url.PathEscape(repo)), nil, nil); err != nil {
				return nil, "", err
			}
			return map[string]any{"ok": true, "starred": !cmd.Bool("unstar")}, fmt.Sprintf("%s/%s", owner, repo), nil
		}),
	}
}

func newDiscussionCommand() *cli.Command {
	return &cli.Command{
		Name:  "discussion",
		Usage: "List, create, and reply to paper discussions / 查看、发起和回复讨论",
		Commands: []*cli.Command{
			{
				Name:      "list",
				Usage:     "List discussions in a paper repository / 列出仓库讨论",
				ArgsUsage: "<owner/repo>",
				Flags:     pageFlags(),
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					var issues []api.Issue
					if err := c.doJSON(ctx, http.MethodGet, repoPath(owner, repo)+"/discussions?"+pageQuery(cmd).Encode(), nil, &issues); err != nil {
						return nil, "", err
					}
					var lines []string
					for _, issue := range issues {
						lines = append(lines, fmt.Sprintf("#%d\t%s\t%s", issue.Index, issue.State, issue.Title))
					}
					return issues, strings.Join(lines, "\n"), nil
				}),
			},
			{
				Name:      "create",
				Usage:     "Start a new discussion optionally anchored to a version/commit and section / 发起讨论，可指定版本和章节",
				ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "title", Required: true, Usage: "Discussion title / 讨论标题"},
					&cli.StringFlag{Name: "body", Usage: "Discussion body / 讨论正文"},
					&cli.StringFlag{Name: "commit", Usage: "Commit SHA to anchor / 关联的提交 SHA"},
					&cli.StringFlag{Name: "version", Usage: "Published version label to anchor / 关联的已发布版本号"},
					&cli.StringFlag{Name: "section", Usage: "Section, figure, or table anchor ID / 章节、图或表的锚点 ID"},
				},
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					commit := strings.TrimSpace(cmd.String("commit"))
					if commit == "" && cmd.String("version") != "" {
						rev, err := c.resolveVersion(ctx, owner, repo, cmd.String("version"))
						if err != nil {
							return nil, "", err
						}
						commit = rev.Commit
					}
					var issue api.Issue
					if err := c.doJSON(ctx, http.MethodPost, repoPath(owner, repo)+"/discussions", api.CreateDiscussionOption{
						Title:   cmd.String("title"),
						Body:    cmd.String("body"),
						Commit:  commit,
						Section: cmd.String("section"),
					}, &issue); err != nil {
						return nil, "", err
					}
					return &issue, fmt.Sprintf("#%d %s (%s)", issue.Index, issue.Title, issue.HTMLURL), nil
				}),
			},
			{
				Name:      "reply",
				Usage:     "Post a reply comment on an existing discussion / 回复已有讨论",
				ArgsUsage: "<owner/repo> <index>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "body", Required: true, Usage: "Reply markdown text / Markdown 回复正文"},
				},
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					idx, err := requireIndexArg(cmd)
					if err != nil {
						return nil, "", err
					}
					var comment api.Comment
					if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/issues/%d/comments", repoPath(owner, repo), idx), api.CreateIssueCommentOption{
						Body: cmd.String("body"),
					}, &comment); err != nil {
						return nil, "", err
					}
					return &comment, fmt.Sprintf("Comment #%d posted (%s) / 已发布回复", comment.ID, comment.HTMLURL), nil
				}),
			},
		},
	}
}

func newPRCommand() *cli.Command {
	return &cli.Command{
		Name:  "pr",
		Usage: "Create, preview, and safely merge paper pull requests / 创建、预览和合并修订请求",
		Commands: []*cli.Command{
			newPRReviewCommand(),
			{
				Name:      "preview",
				Usage:     "Fetch rendered HTML and static validation checks for a PR / 查看修订预览和校验结果",
				ArgsUsage: "<owner/repo> <index>",
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					idx, err := requireIndexArg(cmd)
					if err != nil {
						return nil, "", err
					}
					var preview api.PaperPullPreview
					if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/pulls/%d/paper-preview", repoPath(owner, repo), idx), nil, &preview); err != nil {
						return nil, "", err
					}
					return &preview, fmt.Sprintf("valid=%t head=%s issues=%d", preview.Valid, preview.HeadCommit, len(preview.Issues)), nil
				}),
			},
			{
				Name:      "create",
				Usage:     "Open a pull request between branches / 在两个分支之间发起修订请求",
				ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "head", Required: true, Usage: "Source head branch / 来源分支"},
					&cli.StringFlag{Name: "base", Usage: "Target base branch (defaults to repo default branch) / 目标分支，默认使用仓库默认分支"},
					&cli.StringFlag{Name: "title", Required: true, Usage: "Pull request title / 修订请求标题"},
					&cli.StringFlag{Name: "body", Usage: "Pull request description / 修订请求说明"},
					&cli.Int64Flag{Name: "discussion", Usage: "Link a paper discussion by number / 按编号关联讨论"},
				},
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					baseBranch := strings.TrimSpace(cmd.String("base"))
					if baseBranch == "" {
						var r api.Repository
						if err := c.doJSON(ctx, http.MethodGet, repoPath(owner, repo), nil, &r); err != nil {
							return nil, "", err
						}
						baseBranch = r.DefaultBranch
					}
					body := cmd.String("body")
					if idx := cmd.Int64("discussion"); idx > 0 {
						var topic api.Issue
						if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/issues/%d", repoPath(owner, repo), idx), nil, &topic); err != nil {
							return nil, "", err
						}
						if topic.PullRequest != nil {
							return nil, "", &CLIError{Code: "invalid_discussion", Message: "expected a discussion / 请输入讨论编号", Exit: ExitUsage}
						}
						body = strings.TrimSpace(fmt.Sprintf("%s\n\n[Discussion #%d](%s/%s/%s/discussions/%d)", body, idx, c.BaseURL, url.PathEscape(owner), url.PathEscape(repo), idx))
					}
					var pr api.PullRequest
					if err := c.doJSON(ctx, http.MethodPost, repoPath(owner, repo)+"/pulls", api.CreatePullRequestOption{
						Head:  cmd.String("head"),
						Base:  baseBranch,
						Title: cmd.String("title"),
						Body:  body,
					}, &pr); err != nil {
						return nil, "", err
					}
					return &pr, fmt.Sprintf("#%d %s (%s)", pr.Index, pr.Title, pr.HTMLURL), nil
				}),
			},
			{
				Name:      "merge",
				Usage:     "Merge a pull request with an optional head SHA check / 合并修订请求，可校验来源提交 SHA",
				ArgsUsage: "<owner/repo> <index>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "expect-head", Usage: "Expected PR head commit SHA / 预期的来源提交 SHA"},
					&cli.StringFlag{Name: "style", Value: "merge", Usage: "Merge style (merge, rebase, rebase-merge, squash, fast-forward-only) / 合并方式"},
					&cli.StringFlag{Name: "message", Usage: "Custom merge commit message / 自定义合并提交说明"},
					&cli.BoolFlag{Name: "delete-branch", Usage: "Delete head branch after merge / 合并后删除来源分支"},
				},
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					idx, err := requireIndexArg(cmd)
					if err != nil {
						return nil, "", err
					}
					payload := map[string]any{
						"do":                        cmd.String("style"),
						"head_commit_id":            cmd.String("expect-head"),
						"merge_message_field":       cmd.String("message"),
						"delete_branch_after_merge": cmd.Bool("delete-branch"),
					}
					if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("%s/pulls/%d/merge", repoPath(owner, repo), idx), payload, nil); err != nil {
						return nil, "", err
					}
					return map[string]any{"ok": true, "merged": true, "index": idx}, fmt.Sprintf("Merged #%d / 已合并", idx), nil
				}),
			},
		},
	}
}

func newBuildCommand() *cli.Command {
	return &cli.Command{
		Name:  "build",
		Usage: "Inspect paper validation and PDF build status / 检查原稿校验和 PDF 构建状态",
		Commands: []*cli.Command{
			{
				Name:      "status",
				Usage:     "Check or wait for paper build status on a PR or commit / 查询或等待指定修订请求或提交的构建结果",
				ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.Int64Flag{Name: "pr", Usage: "Pull request index / 修订请求编号"},
					&cli.StringFlag{Name: "commit", Usage: "Commit SHA / 提交 SHA"},
					&cli.BoolFlag{Name: "wait", Usage: "Wait until build completes / 等待构建完成"},
					&cli.DurationFlag{Name: "interval", Value: 2 * time.Second, Usage: "Polling interval when --wait is set / 等待期间的查询间隔"},
					&cli.DurationFlag{Name: "wait-timeout", Value: 10 * time.Minute, Usage: "Maximum wait time when --wait is set / 最长等待时间"},
				},
				Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
					q := make(url.Values)
					if pr := cmd.Int64("pr"); pr > 0 {
						q.Set("pr", strconv.FormatInt(pr, 10))
					}
					if commit := strings.TrimSpace(cmd.String("commit")); commit != "" {
						q.Set("commit", commit)
					}
					suffix := ""
					if len(q) > 0 {
						suffix = "?" + q.Encode()
					}
					endpoint := repoPath(owner, repo) + "/paper/builds" + suffix

					var status api.PaperBuildStatus
					wait := cmd.Bool("wait")
					if wait {
						var cancel context.CancelFunc
						ctx, cancel = context.WithTimeoutCause(ctx, cmd.Duration("wait-timeout"), &CLIError{
							Code: "wait_timeout", Message: "Timed out waiting for the build / 等待构建超时", Retryable: true, Exit: ExitError,
						})
						defer cancel()
					}
					interval := max(cmd.Duration("interval"), 10*time.Millisecond)
					for {
						err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &status)
						if ctx.Err() != nil {
							return nil, "", context.Cause(ctx)
						}
						if err != nil {
							return nil, "", err
						}
						if !wait || status.OverallState != "pending" {
							break
						}
						select {
						case <-ctx.Done():
							return nil, "", context.Cause(ctx)
						case <-time.After(interval):
						}
					}

					if status.OverallState == "failure" {
						return nil, "", &CLIError{
							Code:    "build_failed",
							Message: fmt.Sprintf("paper build failed for %s (%s) / 构建失败", status.Commit, status.ManuscriptDescription),
							Exit:    ExitFailed,
						}
					}
					return &status, fmt.Sprintf("state=%s commit=%s pdf_ready=%t", status.OverallState, status.Commit, status.PDFReady), nil
				}),
			},
		},
	}
}
