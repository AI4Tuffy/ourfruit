// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"testing"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/tests"

	"github.com/stretchr/testify/require"
)

func TestAPIRepositoryCreationTokenScopes(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: "user2"})
	session := loginUser(t, user.Name)

	t.Run("migration rejects public-only tokens", func(t *testing.T) {
		publicOnlyToken := getTokenForLoggedInUser(t, session,
			auth_model.AccessTokenScopeWriteRepository,
			auth_model.AccessTokenScopePublicOnly,
		)
		req := NewRequestWithJSON(t, "POST", "/api/v1/repos/migrate", &api.MigrateRepoOptions{Private: true}).
			AddTokenAuth(publicOnlyToken)
		MakeRequest(t, req, http.StatusForbidden)

		writeRepoToken := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteRepository)
		req = NewRequestWithJSON(t, "POST", "/api/v1/repos/migrate", &api.MigrateRepoOptions{Private: true}).
			AddTokenAuth(writeRepoToken)
		MakeRequest(t, req, http.StatusUnprocessableEntity)
	})

	t.Run("organization creation requires repository scope", func(t *testing.T) {
		orgOnlyToken := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteOrganization)
		req := NewRequestWithJSON(t, "POST", "/api/v1/orgs/org3/repos", &api.CreateRepoOption{Name: "missing-repository-scope"}).
			AddTokenAuth(orgOnlyToken)
		MakeRequest(t, req, http.StatusForbidden)

		orgRepoToken := getTokenForLoggedInUser(t, session,
			auth_model.AccessTokenScopeWriteOrganization,
			auth_model.AccessTokenScopeWriteRepository,
		)
		req = NewRequestWithJSON(t, "POST", "/api/v1/orgs/org3/repos", &api.CreateRepoOption{Name: "repository-scope-allowed"}).
			AddTokenAuth(orgRepoToken)
		resp := MakeRequest(t, req, http.StatusCreated)
		createdRepo := DecodeJSON(t, resp, &api.Repository{})
		require.Equal(t, "org3/repository-scope-allowed", createdRepo.FullName)
	})
}
