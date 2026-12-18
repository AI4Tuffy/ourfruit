// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/json"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
)

type Client struct {
	BaseURL string
	Token   string
	OAuth   bool
	Scopes  []string
	HTTP    *http.Client
}

func NewClient(baseURL, token string, timeout time.Duration) (*Client, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return nil, &CLIError{
			Code:    "missing_url",
			Message: "server URL is required via --url or OURFRUIT_URL / 请指定站点地址",
			Exit:    ExitUsage,
		}
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, &CLIError{
			Code:    "invalid_url",
			Message: "Use an HTTP(S) site URL without credentials, query or fragment / 站点地址须为 HTTP(S)，不含凭据、查询参数或片段",
			Exit:    ExitUsage,
		}
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		BaseURL: trimmed,
		Token:   strings.TrimSpace(token),
		HTTP: &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !strings.EqualFold(req.URL.Host, u.Host) || req.URL.Scheme != u.Scheme || len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		}},
	}, nil
}

func parseOwnerRepo(spec string) (string, string, error) {
	owner, repo, ok := strings.Cut(strings.TrimSpace(spec), "/")
	if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") || owner == "." || owner == ".." || repo == "." || repo == ".." {
		return "", "", &CLIError{
			Code:    "invalid_repo",
			Message: fmt.Sprintf("expected <owner>/<repo>, got %q / 仓库格式有误", spec),
			Exit:    ExitUsage,
		}
	}
	return owner, repo, nil
}

func repoPath(owner, repo string) string {
	return "/api/v1/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
}

func (c *Client) authorize(req *http.Request) {
	if c.OAuth {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	} else if c.Token != "" {
		req.Header.Set("Authorization", "token "+c.Token)
	}
}

func (c *Client) doJSON(ctx context.Context, method, apiPath string, reqBody, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return &CLIError{Code: "encode_error", Message: err.Error(), Exit: ExitError}
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+apiPath, bodyReader)
	if err != nil {
		return &CLIError{Code: "request_error", Message: err.Error(), Exit: ExitError}
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.authorize(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &CLIError{Code: "network_error", Message: err.Error(), Retryable: true, Exit: ExitError}
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return &CLIError{Code: "read_error", Message: err.Error(), Retryable: true, Exit: ExitError}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return MapHTTPStatus(resp.StatusCode, respBytes)
	}
	if out != nil && len(bytes.TrimSpace(respBytes)) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return &CLIError{Code: "decode_error", Message: err.Error(), Exit: ExitError}
		}
	}
	return nil
}

func (c *Client) downloadTo(ctx context.Context, apiPath, outputPath string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+apiPath, nil)
	if err != nil {
		return 0, &CLIError{Code: "request_error", Message: err.Error(), Exit: ExitError}
	}
	c.authorize(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, &CLIError{Code: "network_error", Message: err.Error(), Retryable: true, Exit: ExitError}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
		return 0, MapHTTPStatus(resp.StatusCode, body)
	}

	return saveDownload(resp.Body, outputPath, true)
}

func saveDownload(src io.Reader, outputPath string, overwrite bool) (int64, error) {
	if dir := filepath.Dir(outputPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return 0, &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(outputPath), ".paper-download-*")
	if err != nil {
		return 0, &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	written, err := io.Copy(tmp, src)
	if err != nil {
		return 0, &CLIError{Code: "download_error", Message: err.Error(), Retryable: true, Exit: ExitError}
	}
	if err := tmp.Close(); err != nil {
		return 0, &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
	}
	if !overwrite {
		err := os.Link(tmpName, outputPath)
		if errors.Is(err, fs.ErrExist) {
			return 0, &CLIError{Code: "file_exists", Message: "File exists, use --force to replace it / 文件已存在，使用 --force 覆盖", Exit: ExitConflict}
		}
		if err != nil {
			return 0, &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
		}
		return written, nil
	}
	if err := os.Rename(tmpName, outputPath); err != nil {
		return 0, &CLIError{Code: "write_error", Message: err.Error(), Exit: ExitError}
	}
	cleanup = false
	return written, nil
}

func (c *Client) resolveVersion(ctx context.Context, owner, repo, version string) (*api.PaperRevision, error) {
	target := strings.TrimSpace(version)
	var lastID int64
	for page := 1; ; page++ {
		var revisions []api.PaperRevision
		if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("%s/paper/revisions?limit=100&page=%d", repoPath(owner, repo), page), nil, &revisions); err != nil {
			return nil, err
		}
		for i := range revisions {
			if revisions[i].Version == target {
				return &revisions[i], nil
			}
		}
		if len(revisions) == 0 || revisions[len(revisions)-1].ID == lastID {
			break
		}
		lastID = revisions[len(revisions)-1].ID
	}
	return nil, &CLIError{
		Code:    "not_found",
		Message: fmt.Sprintf("paper revision %q not found in %s/%s / 找不到指定版本", target, owner, repo),
		Status:  http.StatusNotFound,
		Exit:    ExitNotFound,
	}
}

func buildSnapshotQuery(version string, revision int64, commit string, draft bool) (string, error) {
	if revision < 0 {
		return "", &CLIError{Code: "invalid_selector", Message: "Revision ID must be positive / 修订 ID 需为正整数", Exit: ExitUsage}
	}
	count := 0
	if version != "" {
		count++
	}
	if revision > 0 {
		count++
	}
	if commit != "" {
		count++
	}
	if draft {
		count++
	}
	if count > 1 {
		return "", &CLIError{
			Code:    "invalid_selector",
			Message: "specify at most one of --version, --revision, --commit, or --draft / 只能使用一种版本选择方式",
			Exit:    ExitUsage,
		}
	}
	q := make(url.Values)
	if revision > 0 {
		q.Set("revision", strconv.FormatInt(revision, 10))
	} else if commit != "" {
		q.Set("paper_commit", commit)
	} else if draft {
		q.Set("draft", "true")
	}
	if len(q) == 0 {
		return "", nil
	}
	return "?" + q.Encode(), nil
}
