// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"net/http"

	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	shared_mention "github.com/AI4Tuffy/ourfruit/routers/web/shared/mention"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

// GetMentionsInRepo returns JSON data for mention autocomplete (assignees, participants, mentionable teams).
func GetMentionsInRepo(ctx *context.Context) {
	c := shared_mention.NewCollector()

	// Get participants if issue_index is provided
	if issueIndex := ctx.FormInt64("issue_index"); issueIndex > 0 {
		issue, err := issues_model.GetIssueByIndex(ctx, ctx.Repo.Repository.ID, issueIndex)
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			ctx.ServerErrorAuto(err)
			return
		}
		if issue != nil {
			userIDs, err := issue.GetParticipantIDsByIssue(ctx)
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
			users, err := user_model.GetUsersByIDs(ctx, userIDs)
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
			c.AddUsers(ctx, users)
		}
	}

	// Get repo assignees
	assignees, err := repo_model.GetRepoAssignees(ctx, ctx.Repo.Repository)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	c.AddUsers(ctx, assignees)

	// Get mentionable teams for org repos
	if err := c.AddMentionableTeams(ctx, ctx.Doer, ctx.Repo.Owner); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.JSON(http.StatusOK, util.SliceNilAsEmpty(c.Result))
}
