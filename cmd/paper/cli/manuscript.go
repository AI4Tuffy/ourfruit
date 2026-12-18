// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

type manuscript struct {
	File   string `json:"file"`
	Bytes  int64  `json:"bytes"`
	Commit string `json:"commit"`
	SHA    string `json:"sha"`
}

func newSourceCommand() *cli.Command {
	return &cli.Command{
		Name:      "source",
		Usage:     "Download paper.md (body for multi-file papers) / 下载 paper.md，多文件论文仅含正文",
		ArgsUsage: "<owner/repo>",
		Flags: append(selectionFlags(),
			&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Value: "paper.md", Usage: "Destination file path / 保存路径"},
			&cli.BoolFlag{Name: "force", Usage: "Replace an existing file / 覆盖已有文件"},
		),
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			snap, err := readSnapshot(ctx, cmd, c, owner, repo)
			if err != nil {
				return nil, "", err
			}
			var file api.ContentsResponse
			if err = c.doJSON(ctx, http.MethodGet, repoPath(owner, repo)+"/contents/paper.md?ref="+url.QueryEscape(snap.Commit), nil, &file); err != nil {
				return nil, "", err
			}
			if file.Type != "file" || file.Content == nil || file.Encoding == nil || *file.Encoding != "base64" || file.SHA == "" {
				return nil, "", &CLIError{Code: "invalid_response", Message: "Missing paper.md content or SHA / 缺少原稿内容或文件 SHA", Exit: ExitError}
			}
			data, err := base64.StdEncoding.DecodeString(*file.Content)
			if err != nil {
				return nil, "", &CLIError{Code: "decode_error", Message: err.Error(), Exit: ExitError}
			}
			path := cmd.String("output")
			n, err := saveDownload(bytes.NewReader(data), path, cmd.Bool("force"))
			if err != nil {
				return nil, "", err
			}
			return manuscript{File: path, Bytes: n, Commit: snap.Commit, SHA: file.SHA}, fmt.Sprintf("%s (%d bytes)\n--sha %s", path, n, file.SHA), nil
		}),
	}
}

func newUpdateCommand() *cli.Command {
	return &cli.Command{
		Name:      "update",
		Usage:     "Commit an edited paper.md / 提交修改后的原稿",
		ArgsUsage: "<owner/repo>",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "file", Aliases: []string{"f"}, Value: "paper.md", Usage: "Edited manuscript / 修改后的原稿文件"},
			&cli.StringFlag{Name: "sha", Required: true, Usage: "File SHA returned by source / 下载原稿时返回的文件 SHA"},
			&cli.StringFlag{Name: "branch", Usage: "Base branch (defaults to repository default) / 基础分支，默认为仓库默认分支"},
			&cli.StringFlag{Name: "new-branch", Usage: "Create a branch for these changes / 在新分支提交修改"},
			&cli.StringFlag{Name: "message", Aliases: []string{"m"}, Usage: "Commit message / 提交说明"},
		},
		Action: repoAction(func(ctx context.Context, cmd *cli.Command, c *Client, owner, repo string) (any, string, error) {
			sha := strings.TrimSpace(cmd.String("sha"))
			if sha == "" {
				return nil, "", &CLIError{Code: "missing_arg", Message: "Provide the original file SHA with --sha / 请用 --sha 指定原文件的 SHA", Exit: ExitUsage}
			}
			path := cmd.String("file")
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, "", &CLIError{Code: "read_error", Message: err.Error(), Exit: ExitError}
			}
			if len(bytes.TrimSpace(data)) == 0 {
				return nil, "", &CLIError{Code: "empty_source", Message: "Manuscript is empty / 原稿为空", Exit: ExitUsage}
			}
			opt := api.UpdateFileOptions{
				FileOptions: api.FileOptions{BranchName: cmd.String("branch"), NewBranchName: cmd.String("new-branch"), Message: cmd.String("message")},
				SHA:         sha, ContentBase64: base64.StdEncoding.EncodeToString(data),
			}
			var saved api.FileResponse
			if err = c.doJSON(ctx, http.MethodPut, repoPath(owner, repo)+"/contents/paper.md", opt, &saved); err != nil {
				return nil, "", err
			}
			if saved.Commit == nil || saved.Content == nil || saved.Commit.SHA == "" || saved.Content.SHA == "" {
				return nil, "", &CLIError{Code: "invalid_response", Message: "Missing commit or file SHA / 缺少提交或文件 SHA", Exit: ExitError}
			}
			return manuscript{File: path, Bytes: int64(len(data)), Commit: saved.Commit.SHA, SHA: saved.Content.SHA}, fmt.Sprintf("%s\n--sha %s", saved.Commit.SHA, saved.Content.SHA), nil
		}),
	}
}
