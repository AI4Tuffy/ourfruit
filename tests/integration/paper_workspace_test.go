// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AI4Tuffy/ourfruit/cmd/paper/cli"
	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/test"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

func TestPaperWorkspace(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, u *url.URL) {
		defer test.MockVariableValue(&setting.AppVer, "workspace-test")()
		require.NoError(t, auth_model.Init(t.Context()))
		keyring.MockInit()
		dir := t.TempDir()
		for _, name := range []string{"XDG_CONFIG_HOME", "APPDATA", "HOME"} {
			t.Setenv(name, dir)
		}
		t.Setenv("OURFRUIT_TOKEN", "")
		t.Setenv("OURFRUIT_URL", "")
		t.Chdir(dir)
		owner := NewAPITestContext(t, "user2", "workspace")
		session := owner.Session
		guest := NewAPITestContext(t, "user4", "")
		var out bytes.Buffer
		app := papercli.NewApp("test")
		reader, writer := io.Pipe()
		defer reader.Close()
		app.Writer, app.ErrWriter = &out, writer
		done := make(chan error, 1)
		go func() {
			done <- app.Run(t.Context(), []string{"ourfruit", "auth", "login", "--no-browser", "--url", u.String()})
			_ = writer.Close()
		}()
		scanner := bufio.NewScanner(reader)
		require.True(t, scanner.Scan())
		require.True(t, scanner.Scan())
		link, err := url.Parse(scanner.Text())
		require.NoError(t, err)
		q := link.Query()
		require.Equal(t, "S256", q.Get("code_challenge_method"))
		assert.NotEmpty(t, q.Get("state"))
		assert.NotEmpty(t, q.Get("code_challenge"))
		resp := session.MakeRequest(t, NewRequest(t, "GET", link.RequestURI()), http.StatusOK)
		assert.Contains(t, resp.Body.String(), "ourfruit CLI")
		grant := session.MakeRequest(t, NewRequestWithValues(t, "POST", "/login/oauth/grant", map[string]string{
			"client_id": q.Get("client_id"), "scope": q.Get("scope"), "granted": "true", "redirect_uri": q.Get("redirect_uri"), "state": q.Get("state"),
		}), http.StatusSeeOther)
		dest, err := grant.Result().Location()
		require.NoError(t, err)
		require.Equal(t, q.Get("redirect_uri"), dest.Scheme+"://"+dest.Host+dest.Path)
		client := http.Client{Timeout: 3 * time.Second}
		wrong, err := client.Get(q.Get("redirect_uri") + "?state=wrong")
		require.NoError(t, err)
		wrong.Body.Close()
		require.Equal(t, http.StatusBadRequest, wrong.StatusCode)
		response, err := client.Get(dest.String())
		require.NoError(t, err)
		response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		require.NoError(t, <-done, out.String())
		assert.Contains(t, out.String(), "@user2")

		run := func(args ...string) string {
			t.Helper()
			var stdout, stderr bytes.Buffer
			app := papercli.NewApp("test")
			app.Writer, app.ErrWriter = &stdout, &stderr
			err := app.Run(t.Context(), append([]string{"ourfruit", "--json"}, args...))
			require.NoError(t, err, "%s %s", stdout.String(), stderr.String())
			return stdout.String()
		}
		assert.Contains(t, run("auth", "status"), `"login": "user2"`)
		run("auth", "switch", "@user2")
		run("init", "workspace", "--title", "Draft")
		t.Chdir(filepath.Join(dir, "workspace"))
		data, err := os.ReadFile("paper.yaml")
		require.NoError(t, err)
		assert.Contains(t, string(data), "Draft")
		assert.NotContains(t, string(data), "authors")
		require.FileExists(t, "references.yaml")
		require.NoError(t, os.WriteFile("paper.yaml", []byte("title: My study\nabstract: Summary\nlanguage: en\nkeywords: [time, data]\n"), 0o644))
		require.NoError(t, os.WriteFile("paper.md", []byte("## Results\nMeasurements [@result]\n"), 0o644))
		require.NoError(t, os.WriteFile("references.yaml", []byte("- cite_key: result\n  doi: 10.1000/example\n"), 0o644))
		require.NoError(t, os.Mkdir("materials", 0o755))
		require.NoError(t, os.WriteFile("materials/data.csv", []byte("n\n1\n"), 0o644))
		assert.Contains(t, run("preview"), "Measurements")
		run("preview", "-o", "preview.html")
		require.FileExists(t, "preview.html")
		run("submit")
		run("author", "invite", "@user4")
		const repo = "user2/workspace"
		const root = "/api/v1/repos/" + repo
		request := func(method, path string, body any) *RequestWrapper {
			if body == nil {
				return NewRequest(t, method, root+path).AddTokenAuth(owner.Token)
			}
			return NewRequestWithJSON(t, method, root+path, body).AddTokenAuth(owner.Token)
		}
		session.MakeRequest(t, request("GET", "/contents/preview.html", nil), http.StatusNotFound)
		snapshot := func(selector ...string) *api.PaperSnapshot {
			t.Helper()
			var s api.PaperSnapshot
			require.NoError(t, json.Unmarshal([]byte(run(append([]string{"paper", "get", repo}, selector...)...)), &s))
			return &s
		}
		initial := snapshot("--draft")
		require.Len(t, initial.Authors, 1)
		assert.True(t, initial.MultiFile)
		guest.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", root+"/paper/authors", api.PaperAuthorOption{Action: "invite", Login: "user5"}).AddTokenAuth(guest.Token), http.StatusForbidden)
		assert.Contains(t, run("author", "list"), `"accepted": false`)
		assert.Contains(t, run("--token", guest.Token, "--url", u.String(), "author", "invitations"), repo)
		page := guest.Session.MakeRequest(t, NewRequest(t, "GET", "/-/author-invitations"), http.StatusOK)
		assert.Contains(t, page.Body.String(), repo)
		guest.Session.MakeRequest(t, NewRequestWithValues(t, "POST", "/"+repo+"/authors", map[string]string{"action": "accept"}), http.StatusOK)
		assert.NotContains(t, run("author", "list"), `"accepted": false`)
		run("author", "up", "@user4")
		assert.Contains(t, run("preview"), "user4")
		assert.NotContains(t, run("preview", "--offline"), "user4")
		details := run("paper", "get", repo, "--draft")
		assert.Contains(t, details, "My study")
		assert.Contains(t, details, "user4")
		assert.Contains(t, details, "10.1000/example")
		assert.Contains(t, details, "data.csv")
		assert.Contains(t, run("publish"), `"version": "v1"`)
		run("author", "remove", "@user4")
		assert.Equal(t, []string{"user4", initial.Authors[0]}, snapshot("--version", "v1").Authors)
		assert.NotContains(t, run("paper", "get", repo, "--draft"), "user4")
		webInvite := func() {
			session.MakeRequest(t, NewRequestWithValues(t, "POST", "/"+repo+"/authors", map[string]string{"action": "invite", "login": "@user4"}), http.StatusOK)
		}
		reply := func(action string) {
			run("--token", guest.Token, "--url", u.String(), "author", action, "--repo", repo)
		}
		webInvite()
		reply("decline")
		assert.NotContains(t, run("author", "list"), "user4")
		webInvite()
		reply("accept")
		assert.Equal(t, []string{initial.Authors[0], "user4"}, snapshot("--draft").Authors)
		reply("leave")
		assert.Equal(t, initial.Authors, snapshot("--draft").Authors)
		const bodyPath = "/contents/paper.md"
		file := DecodeJSON(t, session.MakeRequest(t, request("GET", bodyPath, nil), http.StatusOK), &api.ContentsResponse{})
		session.MakeRequest(t, request("PUT", bodyPath, &api.UpdateFileOptions{SHA: file.SHA, ContentBase64: base64.StdEncoding.EncodeToString([]byte("Revised on web"))}), http.StatusOK)
		run("sync")
		assert.Contains(t, run("preview"), "Revised on web")
		run("auth", "logout")
		assert.Contains(t, run("auth", "status"), `"authenticated": false`)
	})
}
