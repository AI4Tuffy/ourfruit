// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/paperfile"
	"github.com/AI4Tuffy/ourfruit/modules/process"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

func localGit(ctx context.Context, args ...string) (string, error) {
	cmd := process.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "OURFRUIT_TOKEN=")
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("Git operation failed. Check the paper directory and Git installation / 请检查论文目录及 Git 安装")
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

func currentRepo(ctx context.Context, c *Client) (string, string, error) {
	origin, err := localGit(ctx, "remote", "get-url", "origin")
	if err != nil {
		return "", "", err
	}
	spec, ok := strings.CutPrefix(origin, c.BaseURL+"/")
	if !ok {
		return "", "", errors.New("The repository and signed-in site differ / 论文仓库与登录站点不一致")
	}
	return parseOwnerRepo(strings.TrimSuffix(spec, ".git"))
}

func newInitCommand() *cli.Command {
	return &cli.Command{
		Name: "init", Usage: "Create and clone a paper workspace / 创建并克隆多文件论文", ArgsUsage: "<name>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "title", Usage: "Paper title / 论文标题"},
			&cli.StringFlag{Name: "org", Usage: "Organization / 所属组织"},
			&cli.BoolFlag{Name: "private", Usage: "Create a private paper / 创建私有论文"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			name, err := requireSingleArg(cmd, "name")
			if err != nil {
				return nil, "", err
			}
			if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." || strings.ContainsAny(name, "/\\") || strings.HasPrefix(name, "-") {
				return nil, "", errors.New("Provide a repository name / 请填写论文仓库名")
			}
			if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
				return nil, "", errors.New("Destination already exists or is inaccessible / 目标目录已存在或无法访问")
			}
			if err := process.CommandContext(ctx, "git", "--version").Run(); err != nil {
				return nil, "", errors.New("Install Git first / 请先安装 Git")
			}
			c, err := clientFromCmd(ctx, cmd)
			if err != nil {
				return nil, "", err
			}
			endpoint := "/api/v1/user/repos"
			if org := cmd.String("org"); org != "" {
				endpoint = "/api/v1/orgs/" + url.PathEscape(org) + "/repos"
			}
			var repo api.Repository
			if err = c.doJSON(ctx, "POST", endpoint, api.CreateRepoOption{Name: name, AutoInit: true, PaperTitle: cmd.String("title"), MultiFile: true, Private: cmd.Bool("private")}, &repo); err != nil {
				return nil, "", err
			}
			owner, slug, err := parseOwnerRepo(repo.FullName)
			if err != nil {
				return nil, "", err
			}
			remote := c.BaseURL + "/" + url.PathEscape(owner) + "/" + url.PathEscape(slug) + ".git"
			git := c.remoteGit(ctx, remote, "clone", "--", remote, name)
			git.Stderr = cmd.Root().ErrWriter
			if err = git.Run(); err != nil {
				return nil, "", fmt.Errorf("Created %s. Retry with ourfruit repo clone / 远端已创建，请重新克隆", repo.FullName)
			}
			return &repo, repo.HTMLURL + "\ncd " + name, nil
		}),
	}
}

func readWorkspace() (paperfile.Details, []paperfile.Reference, []byte, error) {
	var d paperfile.Details
	info, err := os.ReadFile(paperfile.DetailsPath)
	if err != nil {
		return d, nil, nil, err
	}
	refs, err := os.ReadFile(paperfile.ReferencesPath)
	if err != nil {
		return d, nil, nil, err
	}
	d, items, err := paperfile.Parse(info, refs)
	if err != nil {
		return d, nil, nil, err
	}
	body, err := os.ReadFile(paperfile.BodyPath)
	return d, items, body, err
}

func previewAuthors(ctx context.Context, cmd *cli.Command) []string {
	if cmd.Bool("offline") {
		return nil
	}
	c, err := clientFromCmd(ctx, cmd)
	if err != nil {
		return nil
	}
	owner, repo, err := currentRepo(ctx, c)
	if err != nil {
		return nil
	}
	var draft api.PaperSnapshot
	if err := c.doJSON(ctx, "GET", repoPath(owner, repo)+"/paper?draft=true", nil, &draft); err != nil {
		_, _ = fmt.Fprintln(cmd.Root().ErrWriter, "Local preview without authors / 无法获取署名，仅预览本地内容")
		return nil
	}
	return draft.Authors
}

func newPreviewCommand() *cli.Command {
	return &cli.Command{Name: "preview", Usage: "Read the local draft or export an HTML preview / 预览本地工作稿或导出 HTML", Flags: []cli.Flag{
		&cli.BoolFlag{Name: "offline", Usage: "Skip fetching the draft byline / 离线预览，不读取站点署名"},
		&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "New HTML file / 新 HTML 文件路径"},
	}, Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		d, refs, body, err := readWorkspace()
		if err != nil {
			return nil, "", err
		}
		authors := previewAuthors(ctx, cmd)
		byline := strings.Join(authors, " · ")
		text := fmt.Sprintf("%s\n%s\n\n%s\n\n%s\n\nReferences / 参考文献  %d", d.Title, byline, d.Abstract, body, len(refs))
		if file := cmd.String("output"); file != "" {
			var out bytes.Buffer
			fmt.Fprintf(&out, "<!doctype html><meta charset=utf-8><meta name=viewport content=\"width=device-width,initial-scale=1\"><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; img-src 'self'; style-src 'unsafe-inline'\"><title>%s</title><style>body{max-width:48rem;margin:auto;padding:2rem;font:18px/1.7 system-ui}img{max-width:100%%}pre{white-space:pre-wrap}</style><h1>%s</h1><p>%s</p><p>%s</p>", html.EscapeString(d.Title), html.EscapeString(d.Title), html.EscapeString(byline), html.EscapeString(d.Abstract))
			if d.BodyFormat == "latex" {
				fmt.Fprintf(&out, "<pre>%s</pre>", html.EscapeString(string(body)))
			} else if err = goldmark.New(goldmark.WithExtensions(extension.GFM)).Convert(body, &out); err != nil {
				return nil, "", err
			}
			if len(refs) > 0 {
				out.WriteString("<h2>References / 参考文献</h2><ol>")
				for _, r := range refs {
					fmt.Fprintf(&out, "<li>%s</li>", html.EscapeString(strings.TrimSpace(r.CiteKey+" "+r.Paper+" "+r.Version+" "+r.DOI+" "+r.ArXiv)))
				}
				out.WriteString("</ol>")
			}
			if _, err = saveDownload(&out, file, false); err != nil {
				return nil, "", err
			}
			text = file
		}
		return map[string]any{"title": d.Title, "authors": authors, "keywords": d.Keywords, "language": d.Language, "abstract": d.Abstract, "body": string(body), "references": refs, "output": cmd.String("output")}, text, nil
	})}
}

type workspace struct {
	client                            *Client
	owner, repo, branch, remote, head string
}

func loadWorkspace(ctx context.Context, cmd *cli.Command) (*workspace, error) {
	c, err := clientFromCmd(ctx, cmd)
	if err != nil {
		return nil, err
	}
	owner, repo, err := currentRepo(ctx, c)
	if err != nil {
		return nil, err
	}
	var r api.Repository
	if err = c.doJSON(ctx, "GET", repoPath(owner, repo), nil, &r); err != nil {
		return nil, err
	}
	branch, err := localGit(ctx, "branch", "--show-current")
	if err != nil || branch == "" || branch != r.DefaultBranch {
		return nil, errors.New("Switch to the default branch first / 请先切换到默认分支")
	}
	prefix, err := localGit(ctx, "rev-parse", "--show-prefix")
	if err != nil || prefix != "" {
		return nil, errors.New("Run in the repository root / 请在论文仓库根目录运行")
	}
	head, err := localGit(ctx, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	remote := c.BaseURL + "/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + ".git"
	return &workspace{c, owner, repo, branch, remote, head}, nil
}

func newSyncCommand() *cli.Command {
	return &cli.Command{Name: "sync", Usage: "Fast-forward to the web draft / 快进同步网页工作稿", Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		w, err := loadWorkspace(ctx, cmd)
		if err != nil {
			return nil, "", err
		}
		git := w.client.remoteGit(ctx, w.remote, "pull", "--ff-only", "--no-rebase", "--", w.remote, w.branch)
		git.Stderr = cmd.Root().ErrWriter
		if err = git.Run(); err != nil {
			return nil, "", errors.New("Cannot fast-forward. Reconcile local changes with Git / 无法快进，请用 Git 处理本地改动")
		}
		head, err := localGit(ctx, "rev-parse", "HEAD")
		return map[string]string{"commit": head}, head, err
	})}
}

var paperPaths = []string{paperfile.DetailsPath, paperfile.BodyPath, paperfile.ReferencesPath, "figures", "materials", "paper.pdf"}

func newSubmitCommand() *cli.Command {
	return &cli.Command{
		Name: "submit", Usage: "Commit and push the paper, PDF, figures and materials / 提交论文、PDF、插图和材料",
		Flags: []cli.Flag{&cli.StringFlag{Name: "message", Aliases: []string{"m"}, Value: "Update paper / 更新论文", Usage: "Commit message / 提交说明"}},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			if _, _, _, err := readWorkspace(); err != nil {
				return nil, "", err
			}
			w, err := loadWorkspace(ctx, cmd)
			if err != nil {
				return nil, "", err
			}
			if changes, err := localGit(ctx, "diff", "--cached", "--name-only"); err != nil || changes != "" {
				return nil, "", errors.New("Commit staged changes separately first / 请先单独处理暂存区已有改动")
			}
			var me api.User
			if err = w.client.doJSON(ctx, "GET", "/api/v1/user", nil, &me); err != nil {
				return nil, "", err
			}
			var info api.CLIInfo
			if err = w.client.doJSON(ctx, "GET", "/api/v1/cli", nil, &info); err != nil {
				return nil, "", err
			}
			if info.NoReplyAddress == "" {
				return nil, "", errors.New("Missing Git email domain. Update the server / 缺少 Git 匿名邮箱域名，请升级站点")
			}
			email := fmt.Sprintf("%d+%s@%s", me.ID, strings.ToLower(me.UserName), info.NoReplyAddress)
			var draft api.PaperSnapshot
			if err = w.client.doJSON(ctx, "GET", repoPath(w.owner, w.repo)+"/paper?draft=true", nil, &draft); err != nil {
				return nil, "", err
			}
			if draft.Commit != w.head {
				if _, err = localGit(ctx, "merge-base", "--is-ancestor", draft.Commit, w.head); err != nil {
					return nil, "", errors.New("The web draft changed. Run ourfruit sync / 网页稿件已更新，请先同步")
				}
				args := []string{"log", "--format=", "--name-only", draft.Commit + "..HEAD", "--", "."}
				for _, path := range paperPaths {
					args = append(args, ":(exclude)"+path)
				}
				other, err := localGit(ctx, args...)
				if err != nil || strings.TrimSpace(other) != "" {
					return nil, "", errors.New("Review and push unrelated commits with Git / 本地有其他文件的提交，请检查后用 Git 推送")
				}
			}
			changes, err := localGit(ctx, append([]string{"status", "--porcelain", "--"}, paperPaths...)...)
			if err != nil {
				return nil, "", err
			}
			if changes != "" {
				paths, err := localGit(ctx, append([]string{"ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, paperPaths...)...)
				if err != nil {
					return nil, "", err
				}
				add := process.CommandContext(ctx, "git", "--literal-pathspecs", "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul")
				add.Stdin = strings.NewReader(paths)
				if err = add.Run(); err != nil {
					return nil, "", errors.New("Git could not stage paper files / 无法暂存论文文件")
				}
				if _, err = localGit(ctx, "-c", "user.name="+me.UserName, "-c", "user.email="+email, "commit", "-m", cmd.String("message")); err != nil {
					return nil, "", errors.New("Cannot commit. Inspect git status / 无法提交，请检查 git status")
				}
			}
			push := w.client.remoteGit(ctx, w.remote, "push", "--", w.remote, "HEAD:refs/heads/"+w.branch)
			push.Stderr = cmd.Root().ErrWriter
			if err = push.Run(); err != nil {
				return nil, "", errors.New("Local commit retained. Check permissions and sync before retrying / 本地提交已保留，请检查权限并同步后重试")
			}
			head, err := localGit(ctx, "rev-parse", "HEAD")
			return map[string]string{"commit": head}, head, err
		}),
	}
}

func newWorkspacePublish() *cli.Command {
	return &cli.Command{Name: "publish", Usage: "Publish this submitted commit / 发布当前已提交的版本", Flags: []cli.Flag{&cli.StringFlag{Name: "title", Usage: "Revision summary / 版本说明"}}, Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		w, err := loadWorkspace(ctx, cmd)
		if err != nil {
			return nil, "", err
		}
		d, _, _, err := readWorkspace()
		if err != nil {
			return nil, "", err
		}
		if changes, err := localGit(ctx, append([]string{"status", "--porcelain", "--"}, paperPaths...)...); err != nil || changes != "" {
			return nil, "", errors.New("Run ourfruit submit before publishing / 请先提交工作稿再发布")
		}
		title := cmd.String("title")
		if title == "" {
			title = d.Title
		}
		return publish(ctx, w.client, w.owner, w.repo, "", w.head, title)
	})}
}
