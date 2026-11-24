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
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/json"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/urfave/cli/v3"
)

func NewCommand() *cli.Command {
	return &cli.Command{
		Name:           "paper",
		Usage:          "Manage ourfruit paper repositories, previews, builds, revisions, and discussions",
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "url",
				Usage:   "ourfruit instance base URL",
				Sources: cli.EnvVars("OURFRUIT_URL"),
			},
			&cli.StringFlag{
				Name:    "token",
				Usage:   "ourfruit personal access token",
				Sources: cli.EnvVars("OURFRUIT_TOKEN"),
			},
			&cli.BoolFlag{
				Name:  "json",
				Usage: "Emit machine-readable JSON output",
			},
			&cli.DurationFlag{
				Name:  "timeout",
				Value: 30 * time.Second,
				Usage: "HTTP request timeout",
			},
		},
		Commands: []*cli.Command{
			newCreateCommand(),
			newGetCommand(),
			newRevisionsCommand(),
			newPublishCommand(),
			newCiteCommand(),
			newPDFCommand(),
			newStarCommand(),
			newDiscussionCommand(),
			newPRCommand(),
			newBuildCommand(),
			newWorkflowCommand(),
		},
	}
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
			var cliErr *CLIError
			if !errors.As(err, &cliErr) {
				cliErr = &CLIError{Code: "error", Message: err.Error(), Exit: ExitError}
			}
			if jsonMode {
				_ = writeJSON(w, map[string]any{"error": cliErr})
				return silentExitError{code: cliErr.ExitCode()}
			}
			return cliErr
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

func clientFromCmd(cmd *cli.Command) (*Client, error) {
	return NewClient(cmd.String("url"), cmd.String("token"), cmd.Duration("timeout"))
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
		return "", &CLIError{Code: "missing_arg", Message: fmt.Sprintf("missing required argument <%s>", name), Exit: ExitUsage}
	}
	return cmd.Args().Get(0), nil
}

func requireOwnerRepo(cmd *cli.Command) (string, string, error) {
	raw, err := requireSingleArg(cmd, "owner/repo")
	if err != nil {
		return "", "", err
	}
	return parseOwnerRepo(raw)
}

func requireIndexArg(cmd *cli.Command, pos int) (int64, error) {
	if cmd.NArg() <= pos {
		return 0, &CLIError{Code: "missing_arg", Message: "missing required index argument", Exit: ExitUsage}
	}
	idx, err := strconv.ParseInt(cmd.Args().Get(pos), 10, 64)
	if err != nil || idx <= 0 {
		return 0, &CLIError{Code: "invalid_index", Message: fmt.Sprintf("invalid index %q", cmd.Args().Get(pos)), Exit: ExitUsage}
	}
	return idx, nil
}

func newCreateCommand() *cli.Command {
	return &cli.Command{
		Name:      "create",
		Usage:     "Create a paper repository",
		ArgsUsage: "<name>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "title", Usage: "Paper title"},
			&cli.StringFlag{Name: "org", Usage: "Organization owner (defaults to authenticated user)"},
			&cli.BoolFlag{Name: "private", Usage: "Create as private repository"},
			&cli.BoolFlag{Name: "no-init", Usage: "Skip initial commit with paper.md"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			name, err := requireSingleArg(cmd, "name")
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
			endpoint := "/api/v1/user/repos"
			if org := strings.TrimSpace(cmd.String("org")); org != "" {
				endpoint = fmt.Sprintf("/api/v1/orgs/%s/repos", url.PathEscape(org))
			}
			payload := map[string]any{
				"name":      name,
				"private":   cmd.Bool("private"),
				"auto_init": !cmd.Bool("no-init"),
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

func newGetCommand() *cli.Command {
	return &cli.Command{
		Name:      "get",
		Usage:     "Read paper snapshot metadata",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "version", Usage: "Published version label (e.g. v1)"},
			&cli.Int64Flag{Name: "revision", Usage: "Published revision ID"},
			&cli.StringFlag{Name: "commit", Usage: "Full commit SHA"},
			&cli.BoolFlag{Name: "draft", Usage: "Read current working draft"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			owner, repo, err := requireOwnerRepo(cmd)
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
			query, err := resolveSelection(ctx, c, owner, repo, cmd)
			if err != nil {
				return nil, "", err
			}
			var snap api.PaperSnapshot
			if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s/paper%s", url.PathEscape(owner), url.PathEscape(repo), query), nil, &snap); err != nil {
				return nil, "", err
			}
			label := "draft"
			if snap.Version != "" {
				label = snap.Version
			}
			return &snap, fmt.Sprintf("%s [%s] (%s)", snap.Title, label, snap.Commit), nil
		}),
	}
}

func newRevisionsCommand() *cli.Command {
	return &cli.Command{
		Name:      "revisions",
		Usage:     "List published paper revisions",
		ArgsUsage: "<owner/repo>",
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			owner, repo, err := requireOwnerRepo(cmd)
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
			var revs []api.PaperRevision
			if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s/paper/revisions", url.PathEscape(owner), url.PathEscape(repo)), nil, &revs); err != nil {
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
		Usage:     "Publish the current working draft or reviewed commit",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "commit", Usage: "Commit SHA at default branch HEAD (defaults to current working draft)"},
			&cli.StringFlag{Name: "title", Usage: "Revision summary title"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			owner, repo, err := requireOwnerRepo(cmd)
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
			commit := strings.TrimSpace(cmd.String("commit"))
			title := strings.TrimSpace(cmd.String("title"))
			if commit == "" || title == "" {
				var draft api.PaperSnapshot
				if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s/paper?draft=true", url.PathEscape(owner), url.PathEscape(repo)), nil, &draft); err != nil {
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
				return nil, "", &CLIError{Code: "missing_arg", Message: "--commit and --title are required", Exit: ExitUsage}
			}
			var rev api.PaperRevision
			if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/paper/revisions", url.PathEscape(owner), url.PathEscape(repo)), api.PublishPaperRevisionOption{
				Commit: commit,
				Title:  title,
			}, &rev); err != nil {
				return nil, "", err
			}
			return &rev, fmt.Sprintf("%s (%s)", rev.Version, rev.URL), nil
		}),
	}
}

func newCiteCommand() *cli.Command {
	return &cli.Command{
		Name:      "cite",
		Usage:     "Export APA or BibTeX citation for a paper revision",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "format", Value: "all", Usage: "Citation format: apa, bibtex, or all"},
			&cli.StringFlag{Name: "version", Usage: "Published version label (e.g. v1)"},
			&cli.Int64Flag{Name: "revision", Usage: "Published revision ID"},
			&cli.StringFlag{Name: "commit", Usage: "Full commit SHA"},
			&cli.BoolFlag{Name: "draft", Usage: "Read citation for working draft"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			owner, repo, err := requireOwnerRepo(cmd)
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
			query, err := resolveSelection(ctx, c, owner, repo, cmd)
			if err != nil {
				return nil, "", err
			}
			var cite api.PaperCitation
			if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s/paper/citation%s", url.PathEscape(owner), url.PathEscape(repo), query), nil, &cite); err != nil {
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
				return nil, "", &CLIError{Code: "invalid_format", Message: "unsupported --format (expected apa, bibtex, or all)", Exit: ExitUsage}
			}
		}),
	}
}

func newPDFCommand() *cli.Command {
	return &cli.Command{
		Name:      "pdf",
		Usage:     "Download compiled or committed paper.pdf",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Value: paper.ManuscriptPDFPath, Usage: "Destination file path"},
			&cli.StringFlag{Name: "version", Usage: "Published version label (e.g. v1)"},
			&cli.Int64Flag{Name: "revision", Usage: "Published revision ID"},
			&cli.StringFlag{Name: "commit", Usage: "Full commit SHA"},
			&cli.BoolFlag{Name: "draft", Usage: "Download PDF for working draft"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			owner, repo, err := requireOwnerRepo(cmd)
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
			query, err := resolveSelection(ctx, c, owner, repo, cmd)
			if err != nil {
				return nil, "", err
			}
			outputPath := cmd.String("output")
			n, err := c.downloadTo(ctx, fmt.Sprintf("/api/v1/repos/%s/%s/paper/pdf%s", url.PathEscape(owner), url.PathEscape(repo), query), outputPath)
			if err != nil {
				return nil, "", err
			}
			return map[string]any{"file": outputPath, "bytes": n}, fmt.Sprintf("Saved %s (%d bytes)", outputPath, n), nil
		}),
	}
}

func newStarCommand() *cli.Command {
	return &cli.Command{
		Name:      "star",
		Usage:     "Star or unstar a paper repository",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "unstar", Usage: "Remove star instead of adding"},
		},
		Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
			owner, repo, err := requireOwnerRepo(cmd)
			if err != nil {
				return nil, "", err
			}
			c, err := clientFromCmd(cmd)
			if err != nil {
				return nil, "", err
			}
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
		Usage: "List, create, and reply to paper discussions",
		Commands: []*cli.Command{
			{
				Name:      "list",
				Usage:     "List discussions in a paper repository",
				ArgsUsage: "<owner/repo>",
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
					var issues []api.Issue
					if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s/discussions", url.PathEscape(owner), url.PathEscape(repo)), nil, &issues); err != nil {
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
				Usage:     "Start a new discussion optionally anchored to a version/commit and section",
				ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "title", Required: true, Usage: "Discussion title"},
					&cli.StringFlag{Name: "body", Usage: "Discussion body"},
					&cli.StringFlag{Name: "commit", Usage: "Commit SHA to anchor"},
					&cli.StringFlag{Name: "version", Usage: "Published version label to anchor"},
					&cli.StringFlag{Name: "section", Usage: "Section, figure, or table anchor ID"},
				},
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
					commit := strings.TrimSpace(cmd.String("commit"))
					if commit == "" && cmd.String("version") != "" {
						rev, err := c.resolveVersion(ctx, owner, repo, cmd.String("version"))
						if err != nil {
							return nil, "", err
						}
						commit = rev.Commit
					}
					var issue api.Issue
					if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/discussions", url.PathEscape(owner), url.PathEscape(repo)), api.CreateDiscussionOption{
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
				Usage:     "Post a reply comment on an existing discussion",
				ArgsUsage: "<owner/repo> <index>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "body", Required: true, Usage: "Reply markdown text"},
				},
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					idx, err := requireIndexArg(cmd, 1)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
					var comment api.Comment
					if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/issues/%d/comments", url.PathEscape(owner), url.PathEscape(repo), idx), api.CreateIssueCommentOption{
						Body: cmd.String("body"),
					}, &comment); err != nil {
						return nil, "", err
					}
					return &comment, fmt.Sprintf("Comment #%d posted (%s)", comment.ID, comment.HTMLURL), nil
				}),
			},
		},
	}
}

func newPRCommand() *cli.Command {
	return &cli.Command{
		Name:  "pr",
		Usage: "Create, preview, and safely merge paper pull requests",
		Commands: []*cli.Command{
			{
				Name:      "preview",
				Usage:     "Fetch rendered HTML and static validation checks for a PR",
				ArgsUsage: "<owner/repo> <index>",
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					idx, err := requireIndexArg(cmd, 1)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
					var preview api.PaperPullPreview
					if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s/pulls/%d/paper-preview", url.PathEscape(owner), url.PathEscape(repo), idx), nil, &preview); err != nil {
						return nil, "", err
					}
					return &preview, fmt.Sprintf("valid=%t head=%s issues=%d", preview.Valid, preview.HeadCommit, len(preview.Issues)), nil
				}),
			},
			{
				Name:      "create",
				Usage:     "Open a pull request between branches",
				ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "head", Required: true, Usage: "Source head branch"},
					&cli.StringFlag{Name: "base", Usage: "Target base branch (defaults to repo default branch)"},
					&cli.StringFlag{Name: "title", Required: true, Usage: "Pull request title"},
					&cli.StringFlag{Name: "body", Usage: "Pull request description"},
				},
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
					baseBranch := strings.TrimSpace(cmd.String("base"))
					if baseBranch == "" {
						var r api.Repository
						if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/v1/repos/%s/%s", url.PathEscape(owner), url.PathEscape(repo)), nil, &r); err != nil {
							return nil, "", err
						}
						baseBranch = r.DefaultBranch
					}
					var pr api.PullRequest
					if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/pulls", url.PathEscape(owner), url.PathEscape(repo)), api.CreatePullRequestOption{
						Head:  cmd.String("head"),
						Base:  baseBranch,
						Title: cmd.String("title"),
						Body:  cmd.String("body"),
					}, &pr); err != nil {
						return nil, "", err
					}
					return &pr, fmt.Sprintf("#%d %s (%s)", pr.Index, pr.Title, pr.HTMLURL), nil
				}),
			},
			{
				Name:      "merge",
				Usage:     "Merge a pull request after verifying head commit SHA",
				ArgsUsage: "<owner/repo> <index>",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "expect-head", Usage: "Expected PR head commit SHA"},
					&cli.StringFlag{Name: "style", Value: "merge", Usage: "Merge style: merge, rebase, rebase-merge, squash, fast-forward-only"},
					&cli.StringFlag{Name: "message", Usage: "Custom merge commit message"},
					&cli.BoolFlag{Name: "delete-branch", Usage: "Delete head branch after merge"},
				},
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					idx, err := requireIndexArg(cmd, 1)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
					payload := map[string]any{
						"do":                        cmd.String("style"),
						"head_commit_id":            cmd.String("expect-head"),
						"merge_message_field":       cmd.String("message"),
						"delete_branch_after_merge": cmd.Bool("delete-branch"),
					}
					if err := c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/pulls/%d/merge", url.PathEscape(owner), url.PathEscape(repo), idx), payload, nil); err != nil {
						return nil, "", err
					}
					return map[string]any{"ok": true, "merged": true, "index": idx}, fmt.Sprintf("Merged #%d", idx), nil
				}),
			},
		},
	}
}

func newBuildCommand() *cli.Command {
	return &cli.Command{
		Name:  "build",
		Usage: "Inspect paper validation and PDF build status",
		Commands: []*cli.Command{
			{
				Name:      "status",
				Usage:     "Check or wait for paper build status on a PR or commit",
				ArgsUsage: "<owner/repo>",
				Flags: []cli.Flag{
					&cli.Int64Flag{Name: "pr", Usage: "Pull request index"},
					&cli.StringFlag{Name: "commit", Usage: "Commit SHA"},
					&cli.BoolFlag{Name: "wait", Usage: "Wait until build completes"},
					&cli.DurationFlag{Name: "interval", Value: 2 * time.Second, Usage: "Polling interval when --wait is set"},
					&cli.DurationFlag{Name: "wait-timeout", Value: 10 * time.Minute, Usage: "Maximum wait time when --wait is set"},
				},
				Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
					owner, repo, err := requireOwnerRepo(cmd)
					if err != nil {
						return nil, "", err
					}
					c, err := clientFromCmd(cmd)
					if err != nil {
						return nil, "", err
					}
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
					endpoint := fmt.Sprintf("/api/v1/repos/%s/%s/paper/builds%s", url.PathEscape(owner), url.PathEscape(repo), suffix)

					var status api.PaperBuildStatus
					deadline := time.Now().Add(cmd.Duration("wait-timeout"))
					interval := max(cmd.Duration("interval"), 10*time.Millisecond)
					for {
						if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &status); err != nil {
							return nil, "", err
						}
						if !cmd.Bool("wait") || status.OverallState != "pending" {
							break
						}
						if time.Now().After(deadline) {
							return nil, "", &CLIError{
								Code:      "wait_timeout",
								Message:   "timed out waiting for paper build completion",
								Retryable: true,
								Exit:      ExitError,
							}
						}
						select {
						case <-ctx.Done():
							return nil, "", &CLIError{Code: "canceled", Message: ctx.Err().Error(), Exit: ExitError}
						case <-time.After(interval):
						}
					}

					if status.OverallState == "failure" {
						if cmd.Bool("json") {
							_ = writeJSON(cmd.Root().Writer, &status)
							return nil, "", silentExitError{code: ExitFailed}
						}
						return nil, "", &CLIError{
							Code:    "build_failed",
							Message: fmt.Sprintf("paper build failed for %s (%s)", status.Commit, status.ManuscriptDescription),
							Exit:    ExitFailed,
						}
					}
					return &status, fmt.Sprintf("state=%s commit=%s pdf_ready=%t", status.OverallState, status.Commit, status.PDFReady), nil
				}),
			},
		},
	}
}

func newWorkflowCommand() *cli.Command {
	return &cli.Command{
		Name:  "workflow",
		Usage: "Generate repository PDF build workflows",
		Commands: []*cli.Command{
			{
				Name:  "init",
				Usage: "Write an Actions workflow file to compile paper.md to paper.pdf",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "engine", Value: "typst", Usage: "PDF engine: typst, pandoc, or weasyprint"},
					&cli.StringFlag{Name: "branch", Value: "main", Usage: "Default branch name"},
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Value: ".gitea/workflows/paper-pdf.yml", Usage: "Target workflow file path"},
					&cli.BoolFlag{Name: "force", Usage: "Overwrite existing file if present"},
				},
				Action: wrapAction(func(_ context.Context, cmd *cli.Command) (any, string, error) {
					yml, err := paper.RenderPDFWorkflow(cmd.String("engine"), cmd.String("branch"))
					if err != nil {
						return nil, "", &CLIError{Code: "invalid_engine", Message: err.Error(), Exit: ExitUsage}
					}
					outPath := cmd.String("output")
					if !cmd.Bool("force") {
						if _, statErr := os.Stat(outPath); statErr == nil {
							return nil, "", &CLIError{Code: "already_exists", Message: outPath + " already exists (use --force to overwrite)", Exit: ExitConflict}
						}
					}
					if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
						return nil, "", &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
					}
					if err := os.WriteFile(outPath, []byte(yml), 0o644); err != nil {
						return nil, "", &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
					}
					return map[string]any{"file": outPath, "engine": cmd.String("engine")}, "Wrote " + outPath, nil
				}),
			},
		},
	}
}
