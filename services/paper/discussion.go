// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"

	"xorm.io/builder"
)

type DiscussionOptions struct {
	db.ListOptions
	RepoID              int64
	OpenChallengeCommit string
	View                string
}

func (o DiscussionOptions) ToConds() builder.Cond {
	cond := builder.Eq{"repo_id": o.RepoID, "is_pull": false}
	if o.OpenChallengeCommit != "" || o.View == "challenges" {
		challenges := repo_model.OpenPaperChallenges("a.issue_id").And(builder.Eq{"issue.repo_id": o.RepoID})
		if o.OpenChallengeCommit != "" {
			challenges.And(builder.Eq{"a.commit_id": o.OpenChallengeCommit})
		}
		return cond.And(builder.In("id", challenges))
	}
	if o.View == "suggestions" {
		return cond.And(builder.Eq{"is_closed": false}, builder.In("id", paper_model.PendingSuggestionIssues()))
	}
	return cond
}

func (DiscussionOptions) ToOrders() string { return "updated_unix DESC, id DESC" }

func NewDiscussion(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, permission access_model.Permission, author *user_model.User, opt api.CreateDiscussionOption) (*issues_model.Issue, error) {
	var anchor *paper_model.DiscussionAnchor
	kind := util.IfZero(opt.TopicType, "discussion")
	if kind != "discussion" && kind != "challenge" && kind != "suggested_edit" {
		return nil, util.ErrInvalidArgument
	}
	if utf8.RuneCountInString(opt.Section) > 255 || strings.ContainsAny(opt.Section, "\r\n") {
		return nil, util.ErrInvalidArgument
	}
	if kind == "suggested_edit" && (strings.TrimSpace(opt.OriginalText) == "" || opt.OriginalText == opt.SuggestedText) {
		return nil, util.ErrInvalidArgument
	}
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
		commit, err := gitRepo.GetCommit(ctx, opt.Commit)
		if err != nil {
			return nil, err
		}
		anchorKind := "paper"
		if opt.Section != "" {
			manuscript, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
			if err != nil {
				return nil, err
			}
			rendered, err := RenderManuscript(ctx, repo, opt.Commit, manuscript, nil, nil)
			if err != nil {
				return nil, err
			}
			if _, ok := rendered.Anchors[opt.Section]; !ok {
				opt.Section = "user-content-" + opt.Section
			}
			anchorKind = rendered.Anchors[opt.Section]
			if anchorKind == "" {
				return nil, util.ErrInvalidArgument
			}
		}
		anchor = &paper_model.DiscussionAnchor{CommitID: opt.Commit, Section: opt.Section, AnchorKind: anchorKind, TopicType: kind}
		if kind == "challenge" {
			rev, err := paper_model.GetPaperRevisionByCommit(ctx, repo.ID, opt.Commit)
			if errors.Is(err, util.ErrNotExist) {
				rev = &paper_model.Revision{RepoID: repo.ID, CommitID: opt.Commit}
			} else if err != nil {
				return nil, err
			}
			anchor.SelfReported, err = HasRevisionAffiliation(ctx, permission, author, rev)
			if err != nil {
				return nil, err
			}
		}
	} else if opt.Section != "" || kind != "discussion" {
		return nil, util.ErrInvalidArgument
	}
	topic := &issues_model.Issue{RepoID: repo.ID, Repo: repo, PosterID: author.ID, Poster: author, Title: opt.Title, Content: strings.TrimSpace(opt.Body)}
	var edit *paper_model.SuggestedEdit
	if kind == "suggested_edit" {
		edit = &paper_model.SuggestedEdit{UserID: author.ID, OriginalText: opt.OriginalText, SuggestedText: opt.SuggestedText}
	}
	if err := issue_service.NewDiscussionIssue(ctx, repo, permission, topic, anchor, edit); err != nil {
		return nil, err
	}
	return topic, nil
}

func AttachAnchors(ctx context.Context, repoURL string, items []*api.Issue) error {
	if len(items) == 0 {
		return nil
	}
	byID := make(map[int64]*api.Issue, len(items))
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		byID[item.ID] = item
		ids = append(ids, item.ID)
	}
	var anchors []paper_model.DiscussionAnchor
	if err := db.GetEngine(ctx).In("issue_id", ids).Find(&anchors); err != nil {
		return err
	}
	for _, a := range anchors {
		byID[a.IssueID].Anchor = &api.PaperAnchor{Commit: a.CommitID, Section: a.Section, AnchorKind: a.AnchorKind, TopicType: a.TopicType, ResolvedRevisionID: a.ResolvedRevisionID, PassageURL: PassageURL(repoURL, a.CommitID, a.Section)}
	}
	return nil
}
