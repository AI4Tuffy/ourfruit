// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package explore

import (
	"net/http"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

// SearchSuggestions renders the panel below the paper search boxes: what is trending, or completions once there is a keyword.
func SearchSuggestions(ctx *context.Context) {
	keyword := ctx.FormTrim("q")
	if !isKeywordValid(keyword) {
		ctx.HTTPError(http.StatusBadRequest)
		return
	}
	ctx.Data["Keyword"] = keyword

	var err error
	if keyword == "" {
		ctx.Data["SuggestedPapers"], err = paper_model.FindTrendingPapers(ctx, 5)
	} else {
		ctx.Data["SuggestedPapers"], err = paper_model.SuggestPapers(ctx, ctx.Doer, keyword, 6)
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if ctx.FormBool("papers_only") {
		ctx.Data["CitationPicker"] = true
		ctx.HTML(http.StatusOK, "explore/suggestions")
		return
	}
	topicDoer, topicLimit := ctx.Doer, 3
	if keyword == "" {
		topicDoer, topicLimit = nil, 6 // the same for everyone, like the trending papers
	}
	if ctx.Data["SuggestedTopics"], err = paper_model.FindPublishedPaperTopics(ctx, topicDoer, 0, keyword, topicLimit); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if keyword != "" && !setting.Service.Explore.DisableUsersPage {
		if ctx.Data["SuggestedUsers"], err = suggestOwners(ctx, keyword, user_model.UserTypeIndividual); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	if keyword != "" && !setting.Service.Explore.DisableOrganizationsPage {
		if ctx.Data["SuggestedOrganizations"], err = suggestOwners(ctx, keyword, user_model.UserTypeOrganization); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	ctx.HTML(http.StatusOK, "explore/suggestions")
}

func suggestOwners(ctx *context.Context, keyword string, ownerType user_model.UserType) ([]*user_model.User, error) {
	opts := user_model.SearchUserOptions{
		Actor:       ctx.Doer,
		Keyword:     keyword,
		Types:       []user_model.UserType{ownerType},
		Visible:     []structs.VisibleType{structs.VisibleTypePublic, structs.VisibleTypeLimited, structs.VisibleTypePrivate},
		OrderBy:     "`user`.name ASC",
		ListOptions: db.ListOptions{Page: 1, PageSize: 3},
	}
	if ownerType == user_model.UserTypeIndividual {
		opts.IsActive = optional.Some(true)
	}
	owners, _, err := user_model.SearchUsers(ctx, opts)
	return owners, err
}
