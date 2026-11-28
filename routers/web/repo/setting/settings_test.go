// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

import (
	"net/http"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/organization"
	"github.com/AI4Tuffy/ourfruit/models/perm"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/contexttest"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"

	"github.com/stretchr/testify/assert"
)

func TestCollaborationPost(t *testing.T) {
	for _, c := range []struct {
		name, collaborator string
		userID             int64
	}{
		{"AddCollaboratorTwice", "user4", 4},
		{"InactiveUser", "user9", 9},
		{"NonExistentUser", "user34", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.NoError(t, unittest.PrepareTestDatabase())
			ctx, _ := contexttest.MockContext(t, "user2/repo1/issues/labels")
			contexttest.LoadUser(t, ctx, 2)
			if c.userID != 0 {
				contexttest.LoadUser(t, ctx, c.userID)
			}
			contexttest.LoadRepo(t, ctx, 1)
			ctx.Req.Form.Set("collaborator", c.collaborator)

			owner := &user_model.User{LowerName: "user2", Type: user_model.UserTypeIndividual}
			ctx.Repo = &context.Repository{Owner: owner}
			if c.userID == 4 {
				ctx.Repo.Repository = &repo_model.Repository{ID: 2, Owner: owner}
			}

			CollaborationPost(ctx)
			assert.Equal(t, http.StatusSeeOther, ctx.Resp.WrittenStatus())

			if c.userID == 4 {
				exists, err := repo_model.IsCollaborator(ctx, ctx.Repo.Repository.ID, 4)
				assert.NoError(t, err)
				assert.True(t, exists)

				// Try adding the same collaborator again
				CollaborationPost(ctx)
				assert.Equal(t, http.StatusSeeOther, ctx.Resp.WrittenStatus())
			}
			assert.NotEmpty(t, ctx.Flash.ErrorMsg)
		})
	}
}

func TestAddTeamPost(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	org := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 26})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 43})
	team := unittest.AssertExistsAndLoadBean(t, &organization.Team{ID: 11})
	repo.Owner = org

	testAddTeamPost := func(t *testing.T, teamName string, repoAdminChangeTeamAccess bool) *context.Context {
		ctx, _ := contexttest.MockContext(t, "org26/repo43")
		ctx.Req.Form.Set("team", teamName)
		org.RepoAdminChangeTeamAccess = repoAdminChangeTeamAccess
		ctx.Repo = &context.Repository{
			Permission: access_model.Permission{AccessMode: perm.AccessModeAdmin},
			Owner:      repo.Owner,
			Repository: repo,
		}
		ctx.Doer = &user_model.User{ID: 1, IsAdmin: true}
		AddTeamPost(ctx)
		return ctx
	}

	t.Run("NonExisting", func(t *testing.T) {
		ctx := testAddTeamPost(t, "team-not-exist", true)
		assert.Equal(t, http.StatusSeeOther, ctx.Resp.WrittenStatus())
		assert.Contains(t, ctx.Flash.ErrorMsg, "form.team_not_exist")
	})
	t.Run("NotAllowed", func(t *testing.T) {
		ctx := testAddTeamPost(t, team.Name, false)
		assert.False(t, repo_service.HasRepository(t.Context(), team, repo.ID))
		assert.Equal(t, http.StatusSeeOther, ctx.Resp.WrittenStatus())
		assert.Contains(t, ctx.Flash.ErrorMsg, "repo.settings.change_team_access_not_allowed")
	})
	t.Run("Allowed", func(t *testing.T) {
		ctx := testAddTeamPost(t, team.Name, true)
		assert.True(t, repo_service.HasRepository(t.Context(), team, repo.ID))
		assert.Equal(t, http.StatusSeeOther, ctx.Resp.WrittenStatus())
		assert.Empty(t, ctx.Flash.ErrorMsg)
		t.Run("Twice", func(t *testing.T) {
			ctx := testAddTeamPost(t, team.Name, true)
			assert.True(t, repo_service.HasRepository(t.Context(), team, repo.ID))
			assert.Equal(t, http.StatusSeeOther, ctx.Resp.WrittenStatus())
			assert.Contains(t, ctx.Flash.ErrorMsg, "repo.settings.add_team_duplicate")
		})
	})
}

func TestDeleteTeam(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())
	ctx, _ := contexttest.MockContext(t, "org3/team1/repo3")

	ctx.Req.Form.Set("id", "2")
	org := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 3})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 3})
	team := unittest.AssertExistsAndLoadBean(t, &organization.Team{ID: 2})
	repo.Owner = org
	org.RepoAdminChangeTeamAccess = true
	ctx.Repo = &context.Repository{
		Permission: access_model.Permission{AccessMode: perm.AccessModeAdmin},
		Owner:      repo.Owner,
		Repository: repo,
	}
	ctx.Doer = &user_model.User{ID: 1, IsAdmin: true}

	assert.True(t, repo_service.HasRepository(t.Context(), team, repo.ID))
	DeleteTeam(ctx)
	assert.False(t, repo_service.HasRepository(t.Context(), team, repo.ID))
}
