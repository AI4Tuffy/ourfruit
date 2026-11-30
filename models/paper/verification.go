// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

type DiscussionAnchor struct {
	IssueID    int64  `xorm:"pk"`
	CommitID   string `xorm:"VARCHAR(64) INDEX NOT NULL"`
	Section    string `xorm:"TEXT"`
	AnchorKind string `xorm:"VARCHAR(16) NOT NULL"`
	TopicType  string `xorm:"VARCHAR(20) NOT NULL"`

	ResolvedRevisionID int64 `xorm:"NOT NULL DEFAULT 0"`
	SelfReported       bool  `xorm:"NOT NULL DEFAULT false"`
}

func (DiscussionAnchor) TableName() string { return "paper_discussion_anchor" }

func DiscussionCounts(ctx context.Context, repoID int64, commit string) (map[string]int64, error) {
	var rows []struct {
		Section string
		Total   int64
	}
	err := db.GetEngine(ctx).Table(new(DiscussionAnchor)).Join("INNER", "issue", "issue.id = paper_discussion_anchor.issue_id").
		Select("section, COUNT(*) AS total").Where("issue.repo_id = ? AND commit_id = ?", repoID, commit).GroupBy("section").Find(&rows)
	counts := make(map[string]int64, len(rows))
	for _, r := range rows {
		counts[r.Section] = r.Total
	}
	return counts, err
}

type Verification struct {
	ID           int64  `xorm:"pk autoincr"`
	RepoID       int64  `xorm:"INDEX NOT NULL"`
	RevisionID   int64  `xorm:"UNIQUE(signal) INDEX NOT NULL"`
	UserID       int64  `xorm:"UNIQUE(signal) NOT NULL"`
	Kind         string `xorm:"UNIQUE(signal) VARCHAR(16) NOT NULL"`
	Verdict      string `xorm:"VARCHAR(16) NOT NULL"`
	Summary      string `xorm:"TEXT NOT NULL"`
	EvidenceURL  string `xorm:"TEXT"`
	DiscussionID int64
	SelfReported bool
	UpdatedUnix  timeutil.TimeStamp
}

func (Verification) TableName() string { return "paper_verification" }

type Bookmark struct {
	ID              int64 `xorm:"pk autoincr"`
	UserID          int64 `xorm:"UNIQUE(reader) NOT NULL"`
	RepoID          int64 `xorm:"UNIQUE(reader) NOT NULL"`
	LastReadVersion int
	Collection      string `xorm:"VARCHAR(100)"`
}

func (Bookmark) TableName() string { return "paper_bookmark" }

func init() {
	db.RegisterModel(new(SuggestedEdit))
	db.RegisterModel(new(PublishRequest))
	db.RegisterModel(new(DiscussionAnchor))
	db.RegisterModel(new(Verification))
	db.RegisterModel(new(Bookmark))
}

func SaveVerification(ctx context.Context, v *Verification) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		// Serialize records with retraction of this revision on both supported databases.
		lock, err := db.GetEngine(ctx).Exec("UPDATE paper_revision SET retracted_unix = 0 WHERE id = ? AND repo_id = ? AND retracted_unix = 0", v.RevisionID, v.RepoID)
		if err != nil {
			return err
		}
		n, err := lock.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return util.ErrAlreadyExist
		}
		_, err = db.GetEngine(ctx).Exec(`INSERT INTO paper_verification
		(repo_id, revision_id, user_id, kind, verdict, summary, evidence_url, discussion_id, self_reported, updated_unix)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (revision_id, user_id, kind) DO UPDATE SET verdict = excluded.verdict, summary = excluded.summary,
		evidence_url = excluded.evidence_url, discussion_id = excluded.discussion_id,
		self_reported = excluded.self_reported, updated_unix = excluded.updated_unix`,
			v.RepoID, v.RevisionID, v.UserID, v.Kind, v.Verdict, v.Summary, v.EvidenceURL, v.DiscussionID, v.SelfReported, timeutil.TimeStampNow())
		return err
	})
}

type VerificationOptions struct {
	db.ListOptions
	RevisionID int64
	Kind       string
}

func (o VerificationOptions) ToConds() builder.Cond {
	return builder.Eq{"revision_id": o.RevisionID, "kind": o.Kind}
}

func (o VerificationOptions) ToOrders() string {
	return "self_reported ASC, CASE WHEN verdict IN ('falsified', 'challenged') THEN 0 ELSE 1 END, updated_unix DESC, id DESC"
}

func VerificationCounts(ctx context.Context, rev *Revision, includeDiscussions bool) (map[string]int64, error) {
	var rows []struct {
		Verdict string
		Total   int64
	}
	err := db.GetEngine(ctx).Table(new(Verification)).Select("verdict, COUNT(*) AS total").
		Where("revision_id = ? AND self_reported = ?", rev.ID, false).GroupBy("verdict").Find(&rows)
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Verdict] = row.Total
	}
	if err == nil && includeDiscussions {
		var n int64
		_, err = db.GetEngine(ctx).SQL(repo_model.OpenPaperChallenges("COUNT(*)").And(builder.Eq{"issue.repo_id": rev.RepoID, "a.commit_id": rev.CommitID})).Get(&n)
		if n > 0 {
			counts["challenged"] += n
		}
	}
	return counts, err
}

func SaveBookmark(ctx context.Context, mark Bookmark) error {
	_, err := db.GetEngine(ctx).Exec(`INSERT INTO paper_bookmark (user_id, repo_id, last_read_version, collection)
		VALUES (?, ?, ?, ?) ON CONFLICT (user_id, repo_id) DO UPDATE SET
		last_read_version = excluded.last_read_version, collection = excluded.collection`, mark.UserID, mark.RepoID, mark.LastReadVersion, mark.Collection)
	return err
}

type BookmarkItem struct {
	Bookmark      `xorm:"extends"`
	OwnerName     string
	Name          string
	LatestVersion int
}

func ListBookmarks(ctx context.Context, user *user_model.User, page db.ListOptions) ([]*BookmarkItem, int64, error) {
	items := make([]*BookmarkItem, 0)
	total, err := db.GetEngine(ctx).Table("paper_bookmark").
		Select("paper_bookmark.*, repository.owner_name, repository.name, COALESCE(paper_revision.version,0) AS latest_version").
		Join("INNER", "repository", "repository.id = paper_bookmark.repo_id").
		Join("LEFT", "paper_metadata", "paper_metadata.repo_id = repository.id").
		Join("LEFT", "paper_revision", "paper_revision.id = paper_metadata.latest_revision_id").
		Where(builder.Eq{"paper_bookmark.user_id": user.ID}.And(builder.In("paper_bookmark.repo_id", accessibleRepoIDs(user)))).
		OrderBy("paper_bookmark.collection, paper_bookmark.id DESC").Limit(page.PageSize, (page.Page-1)*page.PageSize).FindAndCount(&items)
	return items, total, err
}

type PublishRequest struct {
	ID         int64  `xorm:"pk autoincr"`
	RepoID     int64  `xorm:"UNIQUE(request) NOT NULL"`
	UserID     int64  `xorm:"UNIQUE(request) NOT NULL"`
	RequestKey string `xorm:"UNIQUE(request) VARCHAR(128) NOT NULL"`
	CommitID   string `xorm:"VARCHAR(64) NOT NULL"`
	Title      string `xorm:"VARCHAR(255) NOT NULL"`
}

func (PublishRequest) TableName() string { return "paper_publish_request" }

type SuggestedEdit struct {
	ID            int64 `xorm:"pk autoincr"`
	IssueID       int64 `xorm:"INDEX NOT NULL"`
	CommentID     int64 `xorm:"INDEX NOT NULL DEFAULT 0"`
	UserID        int64
	OriginalText  string `xorm:"TEXT NOT NULL"`
	SuggestedText string `xorm:"TEXT NOT NULL"`
	AppliedCommit string `xorm:"VARCHAR(64)"`
}

func (SuggestedEdit) TableName() string { return "paper_suggested_edit" }
