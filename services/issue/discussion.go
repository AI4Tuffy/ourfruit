// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package issue

import (
	"context"
	"net/url"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

type DiscussionOptions struct {
	db.ListOptions
	RepoID int64
}

func (o DiscussionOptions) ToConds() builder.Cond {
	return builder.Eq{"repo_id": o.RepoID, "is_pull": false}
}

func (DiscussionOptions) ToOrders() string { return "updated_unix DESC, id DESC" }

func NewDiscussion(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, permission access_model.Permission, author *user_model.User, opt api.CreateDiscussionOption) (*issues_model.Issue, error) {
	content := strings.TrimSpace(opt.Body)
	if opt.Commit != "" {
		if !permission.CanRead(unit.TypeCode) {
			return nil, util.ErrPermissionDenied
		}
		if !git.IsStringValidObjectID(git.ObjectFormatFromName(repo.ObjectFormatName), opt.Commit) {
			return nil, util.ErrInvalidArgument
		}
		if gitRepo == nil {
			return nil, util.ErrNotExist
		}
		if _, err := gitRepo.GetCommit(ctx, opt.Commit); err != nil {
			return nil, err
		}
		source := repo.HTMLURL(ctx) + "?paper_commit=" + opt.Commit
		if opt.Section != "" {
			source += "#" + (&url.URL{Fragment: opt.Section}).EscapedFragment()
		}
		content = strings.TrimSpace(content + "\n\n<" + source + ">")
	} else if opt.Section != "" {
		return nil, util.ErrInvalidArgument
	}
	topic := &issues_model.Issue{RepoID: repo.ID, Repo: repo, PosterID: author.ID, Poster: author, Title: opt.Title, Content: content}
	if err := NewIssue(ctx, repo, permission, topic, nil, nil, nil, nil); err != nil {
		return nil, err
	}
	return topic, nil
}
