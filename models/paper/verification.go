// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/container"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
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
	DeclaredCoauthor bool   `xorm:"-"`
	Relation         string `xorm:"VARCHAR(24) NOT NULL DEFAULT 'unknown'"`
	LocalEvidence    bool   `xorm:"NOT NULL DEFAULT false"`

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
	db.RegisterModel(new(Authorship))
	db.RegisterModel(new(Bookmark))
}

func lockRevision(ctx context.Context, repoID, revisionID int64, requirePublished bool) error {
	query := "UPDATE paper_revision SET retracted_unix = retracted_unix WHERE id = ? AND repo_id = ?"
	if requirePublished {
		query += " AND retracted_unix = 0"
	}
	result, err := db.GetEngine(ctx).Exec(query, revisionID, repoID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return util.ErrAlreadyExist
	}
	return err
}

func SaveVerification(ctx context.Context, v *Verification) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		// Serialize signals, authorship and retraction on the same immutable revision.
		if err := lockRevision(ctx, v.RepoID, v.RevisionID, true); err != nil {
			return err
		}
		binding, err := getAuthorship(ctx, v.RevisionID, v.UserID)
		if err != nil {
			return err
		}
		observed := v.Relation == "collaborator"
		if (observed && !binding.ObservedCollaborator) || (v.DeclaredCoauthor && !binding.Declared) {
			binding.RepoID = v.RepoID
			binding.Declared = binding.Declared || v.DeclaredCoauthor
			binding.ObservedCollaborator = binding.ObservedCollaborator || observed
			if err := saveAuthorship(ctx, binding); err != nil {
				return err
			}
		}
		existing := new(Verification)
		has, err := db.GetEngine(ctx).Where("revision_id = ? AND user_id = ? AND kind = ?", v.RevisionID, v.UserID, v.Kind).Get(existing)
		if err != nil {
			return err
		}
		if binding.ObservedCollaborator && v.Relation != "publisher" {
			v.Relation = "collaborator"
		} else if v.Relation == "" {
			v.Relation = "unknown"
		}
		if v.Kind == "endorsement" && (binding.relation(v.Relation) != "unknown" || has && existing.Relation != "unknown") {
			return util.ErrPermissionDenied
		}
		if has {
			v.ID = existing.ID
			v.Relation = existing.Relation
		}
		v.SelfReported = existing.SelfReported
		v.UpdatedUnix = timeutil.TimeStampNow()
		if has {
			_, err = db.GetEngine(ctx).ID(v.ID).Cols("verdict", "summary", "evidence_url", "discussion_id", "local_evidence", "updated_unix").Update(v)
		} else {
			_, err = db.GetEngine(ctx).Insert(v)
		}
		v.Relation = binding.relation(v.Relation)
		v.SelfReported = v.SelfReported || v.Relation != "unknown"
		return err
	})
}

type VerificationOptions struct {
	db.ListOptions
	RevisionID    int64
	Kind          string
	UserID        int64
	Verdict       string
	CanReadIssues bool
}

func discussionAccess(readable bool) builder.Cond {
	if readable {
		return builder.Expr("1=1")
	}
	return builder.Expr("1=0")
}

const (
	authorshipJoin = "a.revision_id = paper_verification.revision_id AND a.user_id = paper_verification.user_id"
	reportRelation = `CASE WHEN a.user_confirmed AND a.publisher_confirmed THEN 'coauthor'
		WHEN paper_verification.relation <> 'unknown' THEN paper_verification.relation
		WHEN a.declared OR a.user_confirmed THEN 'declared_coauthor' ELSE 'unknown' END`
)

func ListVerifications(ctx context.Context, o VerificationOptions) ([]*Verification, int64, error) {
	cond := builder.Eq{"paper_verification.revision_id": o.RevisionID}.And(repo_model.PaperReportVisible(discussionAccess(o.CanReadIssues)))
	if o.UserID > 0 {
		cond = cond.And(builder.Eq{"paper_verification.user_id": o.UserID})
	}
	if o.Kind != "" {
		cond = cond.And(builder.Eq{"kind": o.Kind})
	}
	if o.Verdict != "" {
		cond = cond.And(builder.Eq{"verdict": o.Verdict})
	}
	discussionID := "0"
	if o.CanReadIssues {
		discussionID = "COALESCE((SELECT issue.id FROM issue WHERE issue.id = paper_verification.discussion_id AND issue.repo_id = paper_verification.repo_id),0)"
	}
	q := db.GetEngine(ctx).Table(new(Verification)).Join("LEFT", []string{"paper_authorship", "a"}, authorshipJoin).
		Select("paper_verification.id, paper_verification.repo_id, paper_verification.revision_id, paper_verification.user_id, kind, verdict, summary, paper_verification.self_reported, paper_verification.updated_unix, " +
			"CASE WHEN local_evidence THEN '' ELSE evidence_url END AS evidence_url, " + discussionID + " AS discussion_id, " + reportRelation + " AS relation").
		Where(cond).Desc("paper_verification.id")
	if !o.IsListAll() && o.PageSize > 0 {
		db.SetSessionPagination(q, &o.ListOptions)
	}
	rows := make([]*Verification, 0)
	total, err := q.FindAndCount(&rows)
	for _, v := range rows {
		v.SelfReported = v.SelfReported || v.Relation != "unknown"
	}
	return rows, total, err
}

// FindUserVerifications lists the reports and endorsements userID made on papers whose records doer can read, latest first.
func FindUserVerifications(ctx context.Context, doer *user_model.User, userID int64, page db.ListOptions) ([]*Verification, int64, error) {
	issuesReadable := builder.In("paper_verification.repo_id", builder.Select("id").From("repository").Where(repo_model.AccessibleRepositoryCondition(doer, unit.TypeIssues)))
	q := db.GetEngine(ctx).Where(builder.Eq{"user_id": userID}.And(builder.In("repo_id", accessibleRepoIDs(doer)), repo_model.PaperReportVisible(issuesReadable))).
		Cols("id", "repo_id", "revision_id", "kind", "verdict", "summary", "updated_unix").Desc("updated_unix", "id")
	db.SetSessionPagination(q, &page)
	var rows []*Verification
	total, err := q.FindAndCount(&rows)
	if err != nil {
		return nil, 0, fmt.Errorf("FindUserVerifications: %w", err)
	}
	return rows, total, nil
}

func ReportSummaries(ctx context.Context, revisionIDs []int64, issuesReadable builder.Cond) (map[int64]*api.PaperReportSummary, error) {
	summaries := make(map[int64]*api.PaperReportSummary, len(revisionIDs))
	for _, id := range revisionIDs {
		summaries[id] = new(api.PaperReportSummary)
	}
	for ids := range slices.Chunk(slices.Collect(maps.Keys(summaries)), db.DefaultMaxInSize) {
		var rows []struct {
			RevisionID int64
			Verdict    string
			Relation   string
			Total      int64
		}
		err := db.GetEngine(ctx).Table(new(Verification)).Join("LEFT", []string{"paper_authorship", "a"}, authorshipJoin).
			Select("paper_verification.revision_id, verdict, "+reportRelation+" AS relation, COUNT(*) AS total").
			In("paper_verification.revision_id", ids).Where(repo_model.PaperReportVisible(issuesReadable)).
			GroupBy("paper_verification.revision_id, verdict, " + reportRelation).Find(&rows)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			s := summaries[r.RevisionID]
			switch r.Verdict {
			case "endorsed":
				if r.Relation != "unknown" {
					s.AffiliatedEndorsements += r.Total
				} else {
					s.Endorsements += r.Total
				}
			case "reproduced":
				s.Reproduced += r.Total
				if r.Relation != "unknown" {
					s.Affiliated.Reproduced += r.Total
				}
			case "challenged":
				s.Challenged += r.Total
				if r.Relation != "unknown" {
					s.Affiliated.Challenged += r.Total
				}
			case "falsified":
				s.Falsified += r.Total
				if r.Relation != "unknown" {
					s.Affiliated.Falsified += r.Total
				}
			}
		}
	}
	return summaries, nil
}

func VerificationCounts(ctx context.Context, rev *Revision, includeDiscussions bool) (*api.PaperReportSummary, error) {
	summaries, err := ReportSummaries(ctx, []int64{rev.ID}, discussionAccess(includeDiscussions))
	if err != nil {
		return nil, err
	}
	s := summaries[rev.ID]
	if includeDiscussions {
		var n int64
		_, err = db.GetEngine(ctx).SQL(repo_model.OpenPaperChallenges("COUNT(*)").And(builder.Eq{"issue.repo_id": rev.RepoID, "a.commit_id": rev.CommitID})).Get(&n)
		s.OpenChallenges = &n
	}
	return s, err
}

// SaveForLater preserves the collection and reading progress if another tab already saved the paper.
func SaveForLater(ctx context.Context, userID, repoID int64) error {
	_, err := db.GetEngine(ctx).Exec(`INSERT INTO paper_bookmark (user_id, repo_id, last_read_version, collection)
		VALUES (?, ?, 0, '') ON CONFLICT (user_id, repo_id) DO NOTHING`, userID, repoID)
	return err
}

func BookmarkedRepoIDs(ctx context.Context, userID int64, repoIDs []int64) (container.Set[int64], error) {
	var ids []int64
	if len(repoIDs) > 0 {
		if err := db.GetEngine(ctx).Table(new(Bookmark)).Where("user_id = ?", userID).In("repo_id", repoIDs).Cols("repo_id").Find(&ids); err != nil {
			return nil, err
		}
	}
	return container.SetOf(ids...), nil
}

func SaveBookmark(ctx context.Context, mark Bookmark) error {
	_, err := db.GetEngine(ctx).Exec(`INSERT INTO paper_bookmark (user_id, repo_id, last_read_version, collection)
		VALUES (?, ?, ?, ?) ON CONFLICT (user_id, repo_id) DO UPDATE SET
		last_read_version = CASE WHEN excluded.last_read_version > paper_bookmark.last_read_version
			THEN excluded.last_read_version ELSE paper_bookmark.last_read_version END,
		collection = excluded.collection`, mark.UserID, mark.RepoID, mark.LastReadVersion, mark.Collection)
	return err
}

type BookmarkItem struct {
	Bookmark           `xorm:"extends"`
	OwnerName          string
	Name               string
	Title              string
	LatestVersion      int
	LastReadRevisionID int64
	RetractedUnix      timeutil.TimeStamp
}

type BookmarkListOptions struct {
	db.ListOptions
	Keyword string
	View    string
}

func ListBookmarks(ctx context.Context, user *user_model.User, opts BookmarkListOptions) ([]*BookmarkItem, int64, error) {
	cond := builder.Eq{"paper_bookmark.user_id": user.ID}.And(builder.In("paper_bookmark.repo_id", accessibleRepoIDs(user)))
	if opts.Keyword != "" {
		cond = cond.And(builder.Or(
			db.BuildCaseInsensitiveLike("paper_metadata.title", opts.Keyword),
			db.BuildCaseInsensitiveLike("repository.name", opts.Keyword),
			db.BuildCaseInsensitiveLike("repository.owner_name", opts.Keyword),
			db.BuildCaseInsensitiveLike("paper_bookmark.collection", opts.Keyword),
		))
	}
	switch opts.View {
	case "unread":
		cond = cond.And(builder.Eq{"paper_bookmark.last_read_version": 0}, builder.Gt{"paper_revision.version": 0})
	case "updated":
		cond = cond.And(builder.Expr("paper_bookmark.last_read_version > 0 AND paper_revision.version > paper_bookmark.last_read_version"))
	}
	items := make([]*BookmarkItem, 0)
	total, err := db.GetEngine(ctx).Table("paper_bookmark").
		Select(`paper_bookmark.*, repository.owner_name, repository.name, paper_metadata.title,
			COALESCE(paper_revision.version, 0) AS latest_version, COALESCE(last_read.id, 0) AS last_read_revision_id,
			COALESCE(paper_revision.retracted_unix, 0) AS retracted_unix`).
		Join("INNER", "repository", "repository.id = paper_bookmark.repo_id").
		Join("LEFT", "paper_metadata", "paper_metadata.repo_id = repository.id").
		Join("LEFT", "paper_revision", "paper_revision.id = paper_metadata.latest_revision_id").
		Join("LEFT", []string{"paper_revision", "last_read"}, "last_read.repo_id = paper_bookmark.repo_id AND last_read.version = paper_bookmark.last_read_version").
		Where(cond).
		OrderBy("paper_bookmark.collection, paper_bookmark.id DESC").Limit(opts.PageSize, (opts.Page-1)*opts.PageSize).FindAndCount(&items)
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

func PendingSuggestionIssues() *builder.Builder {
	return builder.Select("s.issue_id").From("paper_suggested_edit", "s").
		Where(builder.Eq{"s.applied_commit": ""}.And(builder.Or(
			builder.Eq{"s.comment_id": 0},
			builder.Exists(builder.Select("1").From("comment").Where(
				builder.Expr("comment.id = s.comment_id AND comment.issue_id = s.issue_id"))),
		)))
}
