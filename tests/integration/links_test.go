// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"path"
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertLinkPageComplete(t *testing.T, session *TestSession, link string, containStrings ...string) {
	t.Helper()
	req := NewRequest(t, "GET", link)
	resp := session.MakeRequest(t, req, http.StatusOK)
	assert.True(t, test.IsNormalPageCompleted(resp.Body.String()), "Page did not complete: "+link)
	assert.Equal(t, strings.Count(resp.Body.String(), "<main"), strings.Count(resp.Body.String(), "</main>"), "Unbalanced <main> on: "+link)
	for _, s := range containStrings {
		assert.Contains(t, resp.Body.String(), s, "Page does not contain expected string: "+s)
	}
}

func TestLinks(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	t.Run("NoLogin", testLinksNoLogin)
	t.Run("RedirectsNoLogin", testLinksRedirectsNoLogin)
	t.Run("AsUser", testLinksAsUser)
	t.Run("ApiJson", testLinksApiJson)
}

func testLinksApiJson(t *testing.T) {
	defer test.MockVariableValue(&setting.AppVer, "1.2.3")()
	defer test.MockVariableValue(&setting.AppSubURL)()
	t.Run("Swagger", func(t *testing.T) {
		for _, subURL := range []string{"", "/sub"} {
			setting.AppSubURL = subURL
			resp := MakeRequest(t, NewRequest(t, "GET", "/swagger.v1.json"), http.StatusOK)
			decoded := DecodeJSON(t, resp, &struct {
				BasePath string `json:"basePath"`
				Info     struct {
					Version string `json:"version"`
				}
			}{})
			assert.Equal(t, subURL+"/api/v1", decoded.BasePath)
			assert.Equal(t, "1.2.3", decoded.Info.Version)
		}
	})
	t.Run("OpenAPI3", func(t *testing.T) {
		for _, subURL := range []string{"", "/sub"} {
			setting.AppSubURL = subURL
			resp := MakeRequest(t, NewRequest(t, "GET", "/openapi3.v1.json"), http.StatusOK)
			decoded := DecodeJSON(t, resp, &struct {
				Servers []struct {
					URL string `json:"url"`
				} `json:"servers"`
				Info struct {
					Version string `json:"version"`
				}
			}{})
			assert.Equal(t, subURL+"/api/v1", decoded.Servers[0].URL)
			assert.Equal(t, "1.2.3", decoded.Info.Version)
		}
	})
}

func testLinksNoLogin(t *testing.T) {
	links := []string{
		"/",
		"/explore/repos",
		"/explore/repos?q=test",
		"/explore/users",
		"/explore/users?q=test",
		"/explore/organizations",
		"/explore/organizations?q=test",
		"/user/sign_up",
		"/user/login",
		"/user/forgot_password",
		"/user2/repo1",
		"/user2/repo1/",
		"/user2/repo1/releases/tag/delete-tag", // It's the only one existing record on release.yml which has is_tag: true
		"/api/swagger",
	}
	for _, link := range links {
		assertLinkPageComplete(t, nil, link)
	}
	MakeRequest(t, NewRequest(t, "GET", "/.well-known/security.txt"), http.StatusOK)
	MakeRequest(t, NewRequest(t, "GET", "/ssh_info"), http.StatusOK)
}

func testLinksRedirectsNoLogin(t *testing.T) {
	redirects := []struct{ from, to string }{
		{"/user2/repo1/commits/master", "/user2/repo1/commits/branch/master"},
		{"/user2/repo1/src/master", "/user2/repo1/src/branch/master"},
		{"/user2/repo1/src/master/a%2fb.txt", "/user2/repo1/src/branch/master/a%2fb.txt"},
		{"/user2/repo1/src/master/directory/file.txt?a=1", "/user2/repo1/src/branch/master/directory/file.txt?a=1"},
		{"/user2/repo1/src/branch/master/directory/file.txt?raw=1&other=2", "/user2/repo1/raw/branch/master/directory/file.txt"},
		{"/user2/repo1/tree/a%2fb?a=1", "/user2/repo1/src/a%2fb?a=1"},
		{"/user2/repo1/blob/123456/%20?a=1", "/user2/repo1/src/commit/123456/%20?a=1"},
		{"/user/avatar/GhosT/-1", "/assets/img/avatar_default.png"},
		{"/api/v1/swagger", "/api/swagger"},
	}
	for _, c := range redirects {
		req := NewRequest(t, "GET", c.from)
		resp := MakeRequest(t, req, http.StatusSeeOther)
		assert.Equal(t, path.Join(setting.AppSubURL, c.to), test.RedirectURL(resp))
	}
}

func testLinksAsUser(t *testing.T) {
	// TOOD: it is questionable whether it's worth to keep these tests, these endpoints should have their own tests
	session := loginUser(t, "user2")
	links := []string{
		"/explore/repos",
		"/explore/repos?q=test",
		"/explore/users",
		"/explore/users?q=test",
		"/explore/organizations",
		"/explore/organizations?q=test",
		"/",
		"/dashboard",
		"/user/forgot_password",
		"/api/swagger",
		"/issues",
		"/issues?type=your_repositories&repos=[0]&sort=&state=open",
		"/issues?type=assigned&repos=[0]&sort=&state=open",
		"/issues?type=your_repositories&repos=[0]&sort=&state=closed",
		"/issues?type=assigned&repos=[]&sort=&state=closed",
		"/issues?type=assigned&sort=&state=open",
		"/issues?type=created_by&repos=[1,2]&sort=&state=closed",
		"/issues?type=created_by&repos=[1,2]&sort=&state=open",
		"/pulls",
		"/pulls?type=your_repositories&repos=[2]&sort=&state=open",
		"/pulls?type=assigned&repos=[]&sort=&state=open",
		"/pulls?type=created_by&repos=[0]&sort=&state=open",
		"/pulls?type=your_repositories&repos=[0]&sort=&state=closed",
		"/pulls?type=assigned&repos=[0]&sort=&state=closed",
		"/pulls?type=created_by&repos=[0]&sort=&state=closed",
		"/notifications",
		"/repo/create",
		"/org/create",
		"/user2",
		"/user2?tab=stars",
		"/user2?tab=activity",
		"/user2?tab=organizations",
		"/user/settings",
		"/user/settings/account",
		"/user/settings/security",
		"/user/settings/security/two_factor/enroll",
		"/user/settings/keys",
		"/user/settings/organization",
		"/user/settings/repos",
	}

	for _, link := range links {
		assertLinkPageComplete(t, session, link)
	}

	reqAPI := NewRequestf(t, "GET", "/api/v1/users/user2/repos")
	respAPI := MakeRequest(t, reqAPI, http.StatusOK)
	apiRepos := DecodeJSON(t, respAPI, []*api.Repository{})
	assert.NotEmpty(t, apiRepos)

	defer test.MockVariableValue(&setting.DisableGitHooks, false)()
	_, err := db.GetEngine(t.Context()).ID(2).Cols("allow_git_hook").Update(&user_model.User{AllowGitHook: true})
	require.NoError(t, err)
	repoLinks := []string{
		"",
		"/issues",
		"/pulls",
		"/commits/branch/master",
		"/graph",
		"/settings",
		"/settings/collaboration",
		"/settings/branches",
		"/settings/hooks",

		"/settings/hooks/git",
		"/settings/hooks/git/pre-receive",
		"/settings/hooks/git/update",
		"/settings/hooks/git/post-receive",

		"/releases",
		"/releases/new",
		"/activity",
	}
	for _, link := range repoLinks {
		assertLinkPageComplete(t, session, "/user2/repo1"+link)
	}
}
