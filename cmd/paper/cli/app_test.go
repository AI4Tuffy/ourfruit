// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/json"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

func TestOAuthSession(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	for _, name := range []string{"XDG_CONFIG_HOME", "APPDATA", "HOME"} {
		t.Setenv(name, dir)
	}
	t.Setenv("OURFRUIT_URL", "")
	t.Setenv("OURFRUIT_TOKEN", "")
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/login/oauth/access_token", r.URL.Path)
		assert.Equal(t, "refresh_token", r.FormValue("grant_type"))
		assert.Equal(t, "old-refresh", r.FormValue("refresh_token"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "new-access", "expires_in": 3600, "refresh_token": "new-refresh", "token_type": "Bearer"})
	}))
	defer site.Close()
	cmd := NewApp("test")
	a, path, err := accounts(cmd)
	require.NoError(t, err)
	assert.Equal(t, "https://ourfruit.org", a.Site)
	a.Site = site.URL
	a.Active[a.Site] = "alice"
	require.NoError(t, a.store(&loginSecret{ClientID: "client", Token: &oauth2.Token{AccessToken: "old-access", RefreshToken: "old-refresh", Expiry: time.Now().Add(-time.Hour)}}))
	require.NoError(t, a.save(path))
	client, err := sessionClient(t.Context(), cmd)
	require.NoError(t, err)
	assert.Equal(t, site.URL, client.BaseURL)
	assert.True(t, client.OAuth)
	assert.Equal(t, "new-access", client.Token)
	s, err := a.secret()
	require.NoError(t, err)
	assert.Equal(t, "new-refresh", s.Token.RefreshToken)
	config, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(config), "alice")
	assert.NotContains(t, string(config), "refresh")
	assert.NotContains(t, string(config), "access")
}

func TestCLIInstallation(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "download")
	target := filepath.Join(dir, "bin", "ourfruit")
	require.NoError(t, os.WriteFile(source, []byte("first"), 0o600))
	require.NoError(t, installCLI(source, target))
	require.NoError(t, os.WriteFile(source, []byte("second"), 0o600))
	require.NoError(t, installCLI(source, target))
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "second", string(data))
	require.NoError(t, uninstallCLI(target))
	assert.NoFileExists(t, target)
	assert.NoFileExists(t, target+".install")
	assert.FileExists(t, source)

	require.NoError(t, os.WriteFile(target, []byte("server"), 0o600))
	require.Error(t, installCLI(source, target))
	require.Error(t, uninstallCLI(target))
	require.NoError(t, os.WriteFile(target+".install", []byte(strings.Repeat("0", 64)), 0o600))
	require.Error(t, installCLI(source, target))
	require.Error(t, uninstallCLI(target))
	data, err = os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "server", string(data))
}

func TestOurfruitCLI(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/site/api/v1/cli/releases/latest":
			_ = json.NewEncoder(w).Encode(api.CLIRelease{Version: "2.0", HTMLURL: "https://example.org/site/-/cli"})
		case "/site/api/v1/repos/lab/atlas/paper/builds":
			if r.URL.Query().Get("pr") == "3" {
				_ = json.NewEncoder(w).Encode(api.PaperBuildStatus{OverallState: "pending"})
				return
			}
			_ = json.NewEncoder(w).Encode(api.PaperBuildStatus{OverallState: "failure", Commit: "1234"})
		case "/site/api/v1/repos/search":
			assert.Equal(t, "first paper", r.URL.Query().Get("q"))
			assert.Equal(t, "2", r.URL.Query().Get("page"))
			assert.Equal(t, "7", r.URL.Query().Get("limit"))
			_ = json.NewEncoder(w).Encode(api.SearchResults{OK: true, Data: []*api.Repository{{FullName: "lab/first"}}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer site.Close()
	t.Setenv("OURFRUIT_URL", site.URL+"/site/")
	t.Setenv("OURFRUIT_TOKEN", "private-token")
	run := func(exit int, args ...string) string {
		t.Helper()
		app := NewApp("1.0")
		var output, stderr bytes.Buffer
		app.Writer, app.ErrWriter = &output, &stderr
		err := app.Run(t.Context(), append([]string{"ourfruit"}, args...))
		if exit == ExitOK {
			require.NoError(t, err)
		} else {
			var e cli.ExitCoder
			require.ErrorAs(t, err, &e)
			assert.Equal(t, exit, e.ExitCode())
			var failure struct {
				Error CLIError `json:"error"`
			}
			require.NoError(t, json.Unmarshal(output.Bytes(), &failure), output.String())
			assert.Equal(t, exit, failure.Error.Exit)
			assert.NotEmpty(t, failure.Error.Code)
		}
		assert.Empty(t, stderr.String())
		assert.NotContains(t, output.String(), "private-token")
		return output.String()
	}
	assert.Contains(t, run(ExitOK, "--help"), "ourfruit CLI")
	var version versionInfo
	require.NoError(t, json.Unmarshal([]byte(run(ExitOK, "cli", "version", "--check", "--json")), &version))
	assert.Equal(t, versionInfo{Version: "1.0", OS: runtime.GOOS, Arch: runtime.GOARCH, Latest: "2.0", DownloadURL: "https://example.org/site/-/cli"}, version)
	assert.Contains(t, run(ExitOK, "paper", "feed", "-q", "first paper", "--page", "2", "--limit", "7", "--json"), "lab/first")
	assert.Contains(t, run(ExitFailed, "paper", "build", "status", "lab/atlas", "--json"), "build_failed")
	assert.Contains(t, run(ExitError, "paper", "build", "status", "lab/atlas", "--pr", "3", "--wait", "--interval", "1s", "--wait-timeout", "10ms", "--json"), "wait_timeout")
	for _, args := range [][]string{
		{"--json", "unknown"},
		{"paper", "--json", "unknown"},
		{"paper", "--json", "feed", "--unknown"},
		{"paper", "feed", "--page", "0", "--json"},
		{"paper", "feed", "--timeout", "-1s", "--json"},
		{"paper", "get", "lab/atlas", "extra", "--json"},
		{"paper", "get", "lab/atlas", "--version", "v1", "--draft", "--json"},
		{"paper", "get", "lab/atlas", "--revision", "-1", "--json"},
		{"paper", "update", "lab/atlas", "--json"},
		{"paper", "update", "lab/atlas", "--sha", " ", "--json"},
		{"paper", "bookmark", "save", "--json"},
		{"paper", "pr", "create", "lab/atlas", "--json"},
		{"paper", "pr", "review", "lab/atlas", "0", "--body", "review", "--json"},
	} {
		run(ExitUsage, args...)
	}
}

func TestClientURL(t *testing.T) {
	for _, base := range []string{"ftp://example.org", "http:///local", "https://user:password@example.org", "https://example.org?a=b", "https://example.org/#frag"} {
		_, err := NewClient(base, "", time.Second)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "password")
	}
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("unexpected request to a different site")
	}))
	defer target.Close()
	srv := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	defer srv.Close()
	out, code := runPaperCLI(t, srv.URL, "private-token", "--json", "feed")
	assert.Equal(t, ExitError, code)
	assert.Contains(t, out, "http_error")
	assert.NotContains(t, out, "private-token")
}
