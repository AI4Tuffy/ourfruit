// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package user

import (
	"context"

	activities_model "github.com/AI4Tuffy/ourfruit/models/activities"
	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"

	"xorm.io/builder"
)

var profileActivityFilters = []struct{ View, Label, Icon string }{
	{"", "repo.watch.mode.all", "octicon-rss"},
	{"revisions", "repo.paper.revisions", "octicon-versions"},
	{"discussions", "repo.paper.discussions", "octicon-comment-discussion"},
	{"pulls", "pull_requests", "octicon-git-pull-request"},
	{"commits", "repo.commits", "octicon-git-commit"},
}

const revisionActionMatch = "paper_revision.repo_id = `action`.repo_id AND `action`.ref_name = ? || paper_revision.tag_name"

func profileActivityFilter(view string) (string, builder.Cond) {
	revision := builder.Exists(builder.Select("1").From("paper_revision").Where(builder.Expr(revisionActionMatch, git.TagPrefix)))
	switch view {
	case "revisions":
		return view, builder.Eq{"op_type": activities_model.ActionPublishRelease}.And(revision)
	case "discussions":
		return view, builder.In("op_type", activities_model.ActionCreateIssue, activities_model.ActionCommentIssue,
			activities_model.ActionCloseIssue, activities_model.ActionReopenIssue)
	case "pulls":
		return view, builder.In("op_type", activities_model.ActionCreatePullRequest, activities_model.ActionClosePullRequest,
			activities_model.ActionReopenPullRequest, activities_model.ActionMergePullRequest, activities_model.ActionCommentPull,
			activities_model.ActionApprovePullRequest, activities_model.ActionRejectPullRequest, activities_model.ActionPullReviewDismissed,
			activities_model.ActionPullRequestReadyForReview, activities_model.ActionAutoMergePullRequest)
	case "commits":
		return view, builder.In("op_type", activities_model.ActionCommitRepo, activities_model.ActionMirrorSyncPush).
			And(builder.Neq{"content": ""})
	default:
		// Older releases also emitted a tag push. Keep unrelated tags, including user-created paper-* names.
		return "", builder.Not{builder.Eq{"op_type": activities_model.ActionPushTag}.And(revision)}
	}
}

type profileActivityGroup struct {
	Repo    *repo_model.Repository
	Title   string
	Created timeutil.TimeStamp
	Events  []profileActivityEvent
	Changes activities_model.ActionList
}

type profileActivityEvent struct {
	*activities_model.Action
	Revision *paper_model.Revision
}

func groupProfileActivity(ctx context.Context, items activities_model.ActionList) ([]*profileActivityGroup, error) {
	var repoIDs, releaseIDs []int64
	for _, item := range items {
		repoIDs = append(repoIDs, item.RepoID)
		if item.OpType == activities_model.ActionPublishRelease {
			releaseIDs = append(releaseIDs, item.ID)
		}
	}
	papers, err := paper_model.GetPaperMetadataByRepoIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	revisions := make(map[int64]*paper_model.Revision, len(releaseIDs))
	if len(releaseIDs) > 0 {
		var rows []struct {
			ActionID             int64
			paper_model.Revision `xorm:"extends"`
		}
		if err := db.GetEngine(ctx).Table("paper_revision").Select("`action`.id AS action_id, paper_revision.*").
			Join("INNER", "action", revisionActionMatch, git.TagPrefix).In("`action`.id", releaseIDs).Find(&rows); err != nil {
			return nil, err
		}
		for i := range rows {
			revisions[rows[i].ActionID] = &rows[i].Revision
		}
	}

	var groups []*profileActivityGroup
	var group *profileActivityGroup
	for _, item := range items {
		if item.Repo == nil {
			continue
		}
		if group == nil || group.Repo.ID != item.RepoID || group.Created.FormatDate() != item.CreatedUnix.FormatDate() {
			group = &profileActivityGroup{Repo: item.Repo, Created: item.CreatedUnix}
			if paper := papers[item.RepoID]; paper != nil {
				group.Title = paper.Title
			}
			groups = append(groups, group)
		}
		switch item.OpType {
		case activities_model.ActionCreateRepo, activities_model.ActionCommitRepo, activities_model.ActionPushTag,
			activities_model.ActionDeleteTag, activities_model.ActionDeleteBranch, activities_model.ActionMirrorSyncPush,
			activities_model.ActionMirrorSyncCreate, activities_model.ActionMirrorSyncDelete:
			group.Changes = append(group.Changes, item)
		default:
			group.Events = append(group.Events, profileActivityEvent{Action: item, Revision: revisions[item.ID]})
		}
	}
	return groups, nil
}
