// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"testing"

	asymkey_model "github.com/AI4Tuffy/ourfruit/models/asymkey"
	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUser(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	t.Run("ViewUser", testViewUser)
	t.Run("FollowUser", testUserFollow)
	t.Run("ViewLimitedAndPrivateUserAndRename", testViewLimitedAndPrivateUserAndRename)
}

func testViewUser(t *testing.T) {
	req := NewRequest(t, "GET", "/user2")
	MakeRequest(t, req, http.StatusOK)

	req = NewRequest(t, "GET", "/user2/-/repositories")
	MakeRequest(t, req, http.StatusNotFound)

	req = NewRequest(t, "GET", "/user2.keys")
	resp := MakeRequest(t, req, http.StatusOK)
	assert.Equal(t, `# Gitea isn't a key server. The keys are exported as the user uploaded and might not have been fully verified.
ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQDWVj0fQ5N8wNc0LVNA41wDLYJ89ZIbejrPfg/avyj3u/ZohAKsQclxG4Ju0VirduBFF9EOiuxoiFBRr3xRpqzpsZtnMPkWVWb+akZwBFAx8p+jKdy4QXR/SZqbVobrGwip2UjSrri1CtBxpJikojRIZfCnDaMOyd9Jp6KkujvniFzUWdLmCPxUE9zhTaPu0JsEP7MW0m6yx7ZUhHyfss+NtqmFTaDO+QlMR7L2QkDliN2Jl3Xa3PhuWnKJfWhdAq1Cw4oraKUOmIgXLkuiuxVQ6mD3AiFupkmfqdHq6h+uHHmyQqv3gU+/sD8GbGAhf6ftqhTsXjnv1Aj4R8NoDf9BS6KRkzkeun5UisSzgtfQzjOMEiJtmrep2ZQrMGahrXa+q4VKr0aKJfm+KlLfwm/JztfsBcqQWNcTURiCFqz+fgZw0Ey/de0eyMzldYTdXXNRYCKjs9bvBK+6SSXRM7AhftfQ0ZuoW5+gtinPrnmoOaSCEJbAiEiTO/BzOHgowiM=
`, resp.Body.String())

	_ = db.TruncateBeans(t.Context(), &asymkey_model.PublicKey{})
	_ = db.Insert(t.Context(), &asymkey_model.PublicKey{
		OwnerID: 2,
		Name:    "key-1",
		Content: "ssh-rsa AAAA",
		Type:    asymkey_model.KeyTypeUser,
	}, &asymkey_model.PublicKey{
		OwnerID: 2,
		Name:    "key-2",
		Content: "principal",
		Type:    asymkey_model.KeyTypePrincipal,
	})
	req = NewRequest(t, "GET", "/user2.keys")
	resp = MakeRequest(t, req, http.StatusOK)
	assert.Equal(t, `# Gitea isn't a key server. The keys are exported as the user uploaded and might not have been fully verified.
ssh-rsa AAAA
`, resp.Body.String())
}

func testViewLimitedAndPrivateUserAndRename(t *testing.T) {
	// user 22 is a limited visibility org
	org22 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 22})
	req := NewRequest(t, "GET", "/"+org22.Name)
	MakeRequest(t, req, http.StatusNotFound)
	MakeRequest(t, NewRequest(t, "GET", "/"+org22.Name).SetHeader("Accept", "application/rss+xml"), http.StatusNotFound)

	session := loginUser(t, "user1")
	oldName := org22.Name
	newName := "org22_renamed"
	req = NewRequestWithValues(t, "POST", "/org/"+oldName+"/settings/rename", map[string]string{
		"org_name":     oldName,
		"new_org_name": newName,
	})
	session.MakeRequest(t, req, http.StatusOK)

	unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: newName})
	unittest.AssertNotExistsBean(t, &user_model.User{Name: oldName})

	req = NewRequest(t, "GET", "/"+oldName)
	MakeRequest(t, req, http.StatusNotFound) // anonymous user cannot visit limited visibility org via old name
	req = NewRequest(t, "GET", "/"+oldName)
	session.MakeRequest(t, req, http.StatusTemporaryRedirect) // login user can visit limited visibility org via old name

	// org 23 is a private visibility org
	org23 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 23})
	req = NewRequest(t, "GET", "/"+org23.Name)
	MakeRequest(t, req, http.StatusNotFound)
	strangerSession := loginUser(t, "user4")
	strangerSession.MakeRequest(t, NewRequest(t, "POST", "/"+org23.Name+"?action=follow"), http.StatusNotFound)

	oldName = org23.Name
	newName = "org23_renamed"
	req = NewRequestWithValues(t, "POST", "/org/"+oldName+"/settings/rename", map[string]string{
		"org_name":     oldName,
		"new_org_name": newName,
	})
	session.MakeRequest(t, req, http.StatusOK)

	unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: newName})
	unittest.AssertNotExistsBean(t, &user_model.User{Name: oldName})

	req = NewRequest(t, "GET", "/"+oldName)
	MakeRequest(t, req, http.StatusNotFound) // anonymous user cannot visit limited visibility org via old name
	req = NewRequest(t, "GET", "/"+oldName)
	session.MakeRequest(t, req, http.StatusTemporaryRedirect) // login user can visit limited visibility org via old name

	// user 31 is a private visibility user
	user31 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 31})
	req = NewRequest(t, "GET", "/"+user31.Name)
	MakeRequest(t, req, http.StatusNotFound)
	MakeRequest(t, NewRequest(t, "GET", "/"+user31.Name).SetHeader("Accept", "application/rss+xml"), http.StatusNotFound)
	MakeRequest(t, NewRequest(t, "GET", "/"+user31.Name+".keys"), http.StatusNotFound)
	strangerSession.MakeRequest(t, NewRequest(t, "POST", "/"+user31.Name+"?action=follow"), http.StatusNotFound)

	oldName = user31.Name
	newName = "user31_renamed"
	session2 := loginUser(t, oldName)
	req = NewRequestWithValues(t, "POST", "/user/settings", map[string]string{
		"name":       newName,
		"visibility": "2", // private
	})
	session2.MakeRequest(t, req, http.StatusOK)

	unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: newName})
	unittest.AssertNotExistsBean(t, &user_model.User{Name: oldName})

	req = NewRequest(t, "GET", "/"+oldName)
	MakeRequest(t, req, http.StatusNotFound) // anonymous user cannot visit private visibility user via old name
	req = NewRequest(t, "GET", "/"+oldName)
	session.MakeRequest(t, req, http.StatusTemporaryRedirect) // login user2 can visit private visibility user via old name
}

func testUserFollow(t *testing.T) {
	bot := &user_model.User{
		Name:  "follow-bot",
		Email: "follow-bot@example.com",
		Type:  user_model.UserTypeBot,
	}
	require.NoError(t, user_model.CreateUser(t.Context(), bot, &user_model.Meta{}))

	doer := unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: "user2"})
	session := loginUser(t, doer.Name)

	req := NewRequestWithValues(t, "POST", "/"+bot.Name, map[string]string{"action": "follow"})
	resp := session.MakeRequest(t, req, http.StatusOK)
	assert.Contains(t, resp.Body.String(), `id="profile-avatar-card"`)
	assert.True(t, user_model.IsFollowing(t.Context(), doer.ID, bot.ID))

	req = NewRequestWithValues(t, "POST", "/"+bot.Name, map[string]string{"action": "unfollow"})
	resp = session.MakeRequest(t, req, http.StatusOK)
	assert.Contains(t, resp.Body.String(), `id="profile-avatar-card"`)
	assert.False(t, user_model.IsFollowing(t.Context(), doer.ID, bot.ID))
}
