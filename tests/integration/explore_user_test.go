// Copyright 2024 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"net/http"
	"testing"

	"github.com/AI4Tuffy/ourfruit/tests"

	"github.com/stretchr/testify/assert"
)

func TestExploreUser(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	t.Run("Repos", func(t *testing.T) {
		req := NewRequest(t, "GET", "/explore/repos?q=TheKeyword&topic=1")
		resp := MakeRequest(t, req, http.StatusOK)
		page := NewHTMLParser(t, resp.Body)
		assert.Equal(t, "true", page.Find(`form#paper-search input[type="hidden"][name="topic"]`).AttrOr("value", ""))
		assert.Equal(t, "TheKeyword", page.Find(`input[form="paper-search"][type="search"][name="q"]`).AttrOr("value", ""))
	})

	t.Run("TypeFilter", func(t *testing.T) {
		const query = "?q=R%26D+lab"
		pages := []string{"/explore/repos", "/explore/users", "/explore/organizations"}
		for _, page := range pages {
			links := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", page+query), http.StatusOK).Body).Find(".explore-heading nav a")
			assert.Equal(t, page+query, links.Filter("[aria-current]").AttrOr("href", ""))
			for i, target := range pages {
				assert.Equal(t, target+query, links.Eq(i).AttrOr("href", ""))
			}
		}
	})

	t.Run("Users", func(t *testing.T) {
		cases := []struct{ sortOrder, expected string }{
			{"", "?sort=newest&q="},
			{"newest", "?sort=newest&q="},
			{"oldest", "?sort=oldest&q="},
			{"alphabetically", "?sort=alphabetically&q="},
			{"reversealphabetically", "?sort=reversealphabetically&q="},
		}
		for _, c := range cases {
			req := NewRequest(t, "GET", "/explore/users?sort="+c.sortOrder)
			resp := MakeRequest(t, req, http.StatusOK)
			h := NewHTMLParser(t, resp.Body)
			href, _ := h.Find(`.ui.dropdown .menu a.active.item[href^="?sort="]`).Attr("href")
			assert.Equal(t, c.expected, href)
		}

		// these sort orders shouldn't be supported, to avoid leaking user activity
		cases404 := []string{
			"/explore/users?sort=lastlogin",
			"/explore/users?sort=reverselastlogin",
			"/explore/users?sort=leastupdate",
			"/explore/users?sort=reverseleastupdate",
		}
		for _, c := range cases404 {
			req := NewRequest(t, "GET", c).SetHeader("Accept", "text/html")
			MakeRequest(t, req, http.StatusNotFound)
		}
	})
}
