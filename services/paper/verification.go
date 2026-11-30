// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

const (
	Endorsement = "endorsement"
	Attestation = "attestation"
)

func Status(rev *paper_model.Revision, counts map[string]int64) string {
	switch {
	case rev.RetractedUnix != 0:
		return "retracted"
	case counts["falsified"] > 0:
		return "falsified"
	case counts["challenged"] > 0:
		return "challenged"
	case counts["reproduced"] > 0:
		return "verified"
	default:
		return "pending"
	}
}

func RecordSignal(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, perm access_model.Permission, doer *user_model.User, kind string, opt api.PaperSignalOption) (*api.PaperSignal, error) {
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
	self, err := IsRevisionAuthor(ctx, gitRepo, perm, doer, rev)
	if err != nil {
		return nil, err
	}
	switch kind {
	case Endorsement:
		if self {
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
		}
		if opt.DiscussionID != 0 {
			if !perm.CanRead(unit.TypeIssues) {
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
	err = paper_model.SaveVerification(ctx, &paper_model.Verification{RepoID: repo.ID, RevisionID: rev.ID, UserID: doer.ID, Kind: kind, Verdict: opt.Verdict, Summary: opt.Summary, EvidenceURL: opt.EvidenceURL, DiscussionID: opt.DiscussionID, SelfReported: self})
	return &api.PaperSignal{PaperSignalOption: opt, UserID: doer.ID, SelfReported: self}, err
}

func IsRevisionAuthor(ctx context.Context, gitRepo *git.Repository, perm access_model.Permission, doer *user_model.User, rev *paper_model.Revision) (bool, error) {
	if perm.IsMemberOrCollaborator() || rev.PublisherID == doer.ID {
		return true, nil
	}
	commit, err := gitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return false, err
	}
	author, err := user_model.GetUserByEmail(ctx, commit.Author.Email)
	if user_model.IsErrUserNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return author.ID == doer.ID, nil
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
	if err == nil && n == 0 && rev.RetractionReason != reason {
		return util.ErrAlreadyExist
	}
	return err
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
