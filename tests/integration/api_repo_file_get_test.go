// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"net/url"
	"testing"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"

	"github.com/stretchr/testify/assert"
)

func TestAPIGetRawFile(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, u *url.URL) {
		req := NewRequest(t, "GET", "/api/v1/repos/user2/repo1/media/README.md")
		resp := MakeRequest(t, req, http.StatusOK)
		assert.Equal(t, "# repo1\n\nDescription for repo1", resp.Body.String())

		req = NewRequest(t, "GET", "/api/v1/repos/user2/repo2/media/test.xml").AddTokenAuth(getUserToken(t, "user2", auth_model.AccessTokenScopeReadRepository))
		resp = MakeRequest(t, req, http.StatusOK)
		assert.Equal(t, "text/plain; charset=utf-8", resp.Header().Get("Content-Type"))
	})
}
