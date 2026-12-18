// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/references"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

const (
	Endorsement = "endorsement"
	Attestation = "attestation"
)

func Lifecycle(rev *paper_model.Revision) string {
	if rev == nil {
		return "draft"
	}
	if rev.RetractedUnix != 0 {
		return "retracted"
	}
	return "published"
}

func revisionRole(ctx context.Context, perm access_model.Permission, doer *user_model.User, rev *paper_model.Revision) (string, error) {
	if rev.PublisherID == doer.ID {
		return "publisher", nil
	}
	if !perm.IsMemberOrCollaborator() {
		return "unknown", nil
	}
	if !doer.IsAdmin {
		return "collaborator", nil
	}
	// Instance-wide administration grants access to repositories outside the administrator's team.
	repo, err := repo_model.GetRepositoryByID(ctx, rev.RepoID)
	if err != nil {
		return "", err
	}
	if repo.OwnerID == doer.ID {
		return "collaborator", nil
	}
	collaborator, err := repo_model.IsCollaborator(ctx, repo.ID, doer.ID)
	if err != nil {
		return "", err
	}
	if collaborator {
		return "collaborator", nil
	}
	teams, err := organization.GetUserRepoTeams(ctx, repo.OwnerID, doer.ID, repo.ID)
	if err != nil {
		return "", err
	}
	if len(teams) > 0 {
		return "collaborator", nil
	}
	return "unknown", nil
}

func CanReadReportDiscussions(perm access_model.Permission, doer *user_model.User) bool {
	return perm.CanRead(unit.TypeIssues) && TokenCanReadReportDiscussions(doer)
}

func TokenCanReadReportDiscussions(doer *user_model.User) bool {
	scope, scoped := user_model.GetDoerTokenScope(doer)
	if !scoped {
		return true
	}
	ok, err := scope.HasScope(auth_model.AccessTokenScopeReadIssue)
	return err == nil && ok
}

func RecordSignal(ctx context.Context, repo *repo_model.Repository, perm access_model.Permission, doer *user_model.User, kind string, opt api.PaperSignalOption) (*api.PaperSignal, error) {
	opt.Summary = strings.TrimSpace(opt.Summary)
	if opt.Revision <= 0 || opt.Summary == "" || utf8.RuneCountInString(opt.Summary) > 4000 || len(opt.EvidenceURL) > 2048 || opt.DiscussionID < 0 {
		return nil, util.ErrInvalidArgument
	}
	rev, err := paper_model.ResolvePaperRevision(ctx, repo.ID, opt.Revision)
	if err != nil {
		return nil, err
	}
	if rev.RetractedUnix != 0 {
		return nil, util.ErrAlreadyExist
	}
	role, err := revisionRole(ctx, perm, doer, rev)
	if err != nil {
		return nil, err
	}
	switch kind {
	case Endorsement:
		if opt.DeclaredCoauthor {
			return nil, util.ErrPermissionDenied
		}
		if opt.Verdict != "" || opt.EvidenceURL != "" || opt.DiscussionID != 0 {
			return nil, util.ErrInvalidArgument
		}
		opt.Verdict = "endorsed"
	case Attestation:
		switch opt.Verdict {
		case "reproduced", "challenged", "falsified":
		default:
			return nil, util.ErrInvalidArgument
		}
		if opt.EvidenceURL == "" && opt.DiscussionID == 0 {
			return nil, util.ErrInvalidArgument
		}
		if opt.EvidenceURL != "" {
			u, err := url.Parse(opt.EvidenceURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
				return nil, util.ErrInvalidArgument
			}
			site, err := url.Parse(setting.AppURL)
			if err != nil {
				return nil, err
			}
			owner, name, index, local := references.DiscussionURL(site, u)
			if local {
				if !CanReadReportDiscussions(perm, doer) {
					return nil, util.ErrPermissionDenied
				}
				if index <= 0 || !strings.EqualFold(owner, repo.OwnerName) || !strings.EqualFold(name, repo.Name) {
					return nil, util.ErrInvalidArgument
				}
				var target struct{ ID int64 }
				ok, err := db.GetEngine(ctx).Table("issue").Where("repo_id = ? AND `index` = ?", repo.ID, index).Get(&target)
				if err != nil {
					return nil, err
				}
				if !ok || opt.DiscussionID != 0 && opt.DiscussionID != target.ID {
					return nil, util.ErrInvalidArgument
				}
				opt.DiscussionID = target.ID
				opt.EvidenceURL = ""
			}
		}
		if opt.DiscussionID != 0 {
			if !CanReadReportDiscussions(perm, doer) {
				return nil, util.ErrPermissionDenied
			}
			ok, err := db.GetEngine(ctx).Table("paper_discussion_anchor").Join("INNER", "issue", "issue.id = paper_discussion_anchor.issue_id").
				Where("issue.repo_id = ? AND issue.id = ? AND paper_discussion_anchor.commit_id = ?", repo.ID, opt.DiscussionID, rev.CommitID).Exist()
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, util.ErrInvalidArgument
			}
		}
	default:
		return nil, util.ErrInvalidArgument
	}
	opt.Revision = rev.ID
	v := &paper_model.Verification{RepoID: repo.ID, RevisionID: rev.ID, UserID: doer.ID, Kind: kind, Verdict: opt.Verdict, Summary: opt.Summary, EvidenceURL: opt.EvidenceURL, DiscussionID: opt.DiscussionID, Relation: role, DeclaredCoauthor: opt.DeclaredCoauthor}
	if err := paper_model.SaveVerification(ctx, v); err != nil {
		return nil, err
	}
	return &api.PaperSignal{PaperSignalOption: opt, UserID: doer.ID, Relation: v.Relation, SelfReported: v.SelfReported}, nil
}

func HasRevisionAffiliation(ctx context.Context, perm access_model.Permission, doer *user_model.User, rev *paper_model.Revision) (bool, error) {
	role, err := revisionRole(ctx, perm, doer, rev)
	if err != nil {
		return false, err
	}
	if role != "unknown" || rev.ID == 0 {
		return role != "unknown", nil
	}
	relation, err := paper_model.RevisionRelation(ctx, rev.ID, doer.ID, role)
	return relation != "unknown", err
}

func WithdrawSignal(ctx context.Context, repoID, revisionID, userID int64, kind string) error {
	if revisionID <= 0 || userID <= 0 || (kind != Endorsement && kind != Attestation) {
		return util.ErrInvalidArgument
	}
	rev, err := paper_model.ResolvePaperRevision(ctx, repoID, revisionID)
	if err != nil {
		return err
	}
	return db.DeleteBeans(ctx, &paper_model.Verification{RevisionID: rev.ID, RepoID: repoID, UserID: userID, Kind: kind})
}

func ConfirmAuthorship(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, doer *user_model.User, revisionID, userID int64, byline string) error {
	if revisionID <= 0 || userID <= 0 {
		return util.ErrInvalidArgument
	}
	rev, err := paper_model.ResolvePaperRevision(ctx, repo.ID, revisionID)
	if err != nil {
		return err
	}
	if doer.ID != userID && doer.ID != rev.PublisherID {
		return util.ErrPermissionDenied
	}
	if userID == rev.PublisherID {
		return util.ErrInvalidArgument
	}
	byline = strings.TrimSpace(byline)
	if byline == "" {
		return util.ErrInvalidArgument
	}
	if _, err = user_model.GetUserByID(ctx, userID); err != nil {
		return err
	}
	commit, err := gitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return err
	}
	m, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(m.Metadata.Authors, func(s string) bool { return strings.TrimSpace(s) == byline }) {
		return util.ErrInvalidArgument
	}
	return paper_model.ConfirmAuthorship(ctx, rev, doer.ID, userID, byline)
}

func RemoveAuthorship(ctx context.Context, repoID, revisionID int64, doer *user_model.User, userID int64) error {
	if revisionID <= 0 || userID <= 0 {
		return util.ErrInvalidArgument
	}
	rev, err := paper_model.ResolvePaperRevision(ctx, repoID, revisionID)
	if err != nil {
		return err
	}
	frozen, err := paper_model.Authors(ctx, repoID, rev.ID)
	if err != nil {
		return err
	}
	if len(frozen) > 0 {
		return util.ErrPermissionDenied
	}
	return paper_model.RemoveAuthorship(ctx, rev, doer.ID, userID)
}

func Retract(ctx context.Context, repoID, revisionID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if revisionID <= 0 || reason == "" || utf8.RuneCountInString(reason) > 4000 {
		return util.ErrInvalidArgument
	}
	rev, err := paper_model.ResolvePaperRevision(ctx, repoID, revisionID)
	if err != nil {
		return err
	}
	n, err := db.GetEngine(ctx).ID(rev.ID).Where("retracted_unix = 0").Cols("retracted_unix", "retraction_reason").Update(&paper_model.Revision{RetractedUnix: timeutil.TimeStampNow(), RetractionReason: reason})
	if err != nil || n > 0 {
		return err
	}
	rev, err = paper_model.GetPaperRevisionByID(ctx, rev.ID)
	if err != nil {
		return err
	}
	if rev.RetractionReason != reason {
		return util.ErrAlreadyExist
	}
	return nil
}

func Bookmark(ctx context.Context, repoID, userID int64, opt api.PaperBookmarkOption) error {
	if utf8.RuneCountInString(opt.Collection) > 100 || opt.Revision < 0 {
		return util.ErrInvalidArgument
	}
	version := 0
	if opt.Revision != 0 {
		rev, err := paper_model.ResolvePaperRevision(ctx, repoID, opt.Revision)
		if err != nil {
			return err
		}
		version = rev.Version
	}
	return paper_model.SaveBookmark(ctx, paper_model.Bookmark{UserID: userID, RepoID: repoID, Collection: strings.TrimSpace(opt.Collection), LastReadVersion: version})
}
