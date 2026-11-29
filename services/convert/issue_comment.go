// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package convert

import (
	"context"

	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
)

// ToAPIComment converts a issues_model.Comment to the api.Comment format for API usage
func ToAPIComment(ctx context.Context, repo *repo_model.Repository, c *issues_model.Comment) *api.Comment {
	return &api.Comment{
		ID:          c.ID,
		Poster:      ToAuthor(ctx, c.Poster, c.OriginalAuthor, nil),
		HTMLURL:     c.HTMLURL(ctx),
		IssueURL:    c.IssueURL(ctx),
		PRURL:       c.PRURL(ctx),
		Body:        c.Content,
		Attachments: ToAPIAttachments(ctx, repo, c.Attachments),
		Created:     c.CreatedUnix.AsTime(),
		Updated:     c.UpdatedUnix.AsTime(),
	}
}
