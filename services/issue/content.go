// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package issue

import (
	"context"

	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
)

// ChangeContent changes issue content, as the given user.
func ChangeContent(ctx context.Context, issue *issues_model.Issue, doer *user_model.User, content string, contentVersion int) error {
	if err := issue.LoadRepo(ctx); err != nil {
		return err
	}

	if user_model.IsUserBlockedBy(ctx, doer, issue.PosterID, issue.Repo.OwnerID) {
		if !access_model.IsUserRepoAdmin(ctx, issue.Repo, doer) {
			return user_model.ErrBlockedUser
		}
	}

	return issues_model.ChangeIssueContent(ctx, issue, doer, content, contentVersion)
}
