// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/container"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

const RevisionTagPrefix = "paper-"

// IsPaperRevisionTag reports whether tagName matches a published paper revision tag.
func IsPaperRevisionTag(tagName string) bool {
	sha, ok := strings.CutPrefix(tagName, RevisionTagPrefix)
	return ok && (git.IsStringValidObjectID(git.Sha1ObjectFormat, sha) || git.IsStringValidObjectID(git.Sha256ObjectFormat, sha))
}

// Revision represents a published, immutable paper revision.
type Revision struct {
	ID            int64              `xorm:"pk autoincr"`
	RepoID        int64              `xorm:"UNIQUE(repo_version) NOT NULL"`
	Version       int                `xorm:"UNIQUE(repo_version) NOT NULL"`
	ReleaseID     int64              `xorm:"INDEX NOT NULL DEFAULT 0"` // legacy release.id fallback for old ?revision= links
	TagName       string             `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
	Title         string             `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
	Note          string             `xorm:"TEXT"`
	CommitID      string             `xorm:"VARCHAR(64) INDEX NOT NULL"`
	PublisherID   int64              `xorm:"INDEX NOT NULL DEFAULT 0"`
	Publisher     *user_model.User   `xorm:"-"`
	PublishedUnix timeutil.TimeStamp `xorm:"INDEX NOT NULL DEFAULT 0"`
	CreatedUnix   timeutil.TimeStamp `xorm:"created"`
}

func (Revision) TableName() string { return "paper_revision" }

func init() {
	db.RegisterModel(new(Revision))
}

// FindRevisionsOptions filters paper revisions for listing and counting.
type FindRevisionsOptions struct {
	db.ListOptions
	RepoID   int64
	TagNames []string
}

func (opts *FindRevisionsOptions) ToConds() builder.Cond {
	cond := builder.NewCond()
	if opts.RepoID > 0 {
		cond = cond.And(builder.Eq{"repo_id": opts.RepoID})
	}
	if len(opts.TagNames) > 0 {
		cond = cond.And(builder.In("tag_name", opts.TagNames))
	}
	return cond
}

func (opts *FindRevisionsOptions) ToOrders() string {
	return "version DESC, id DESC"
}

// FindPaperRevisions returns paper revisions matching opts.
func FindPaperRevisions(ctx context.Context, opts *FindRevisionsOptions) ([]*Revision, int64, error) {
	revs, total, err := db.FindAndCount[Revision](ctx, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("FindPaperRevisions: %w", err)
	}
	return revs, total, nil
}

// CountPaperRevisions counts paper revisions matching opts.
func CountPaperRevisions(ctx context.Context, opts *FindRevisionsOptions) (int64, error) {
	total, err := db.Count[Revision](ctx, opts)
	if err != nil {
		return 0, fmt.Errorf("CountPaperRevisions: %w", err)
	}
	return total, nil
}

// GetPaperRevisionByID returns util.ErrNotExist when the revision does not exist.
func GetPaperRevisionByID(ctx context.Context, id int64) (*Revision, error) {
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"id": id})
	if err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByID: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return rev, nil
}

// GetPaperRevisionByIDs returns revisions keyed by ID.
func GetPaperRevisionByIDs(ctx context.Context, ids []int64) (map[int64]*Revision, error) {
	result := make(map[int64]*Revision, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	var rows []*Revision
	if err := db.GetEngine(ctx).In("id", ids).Find(&rows); err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByIDs: %w", err)
	}
	for _, row := range rows {
		result[row.ID] = row
	}
	return result, nil
}

// GetPaperRevisionByReleaseID returns util.ErrNotExist when no revision matches legacy release_id.
func GetPaperRevisionByReleaseID(ctx context.Context, releaseID int64) (*Revision, error) {
	if releaseID <= 0 {
		return nil, util.ErrNotExist
	}
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"release_id": releaseID})
	if err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByReleaseID: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return rev, nil
}

// ResolvePaperRevision looks up a repository revision by primary ID, falling back to legacy release_id.
func ResolvePaperRevision(ctx context.Context, repoID, id int64) (*Revision, error) {
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"id": id, "repo_id": repoID})
	if err != nil {
		return nil, fmt.Errorf("ResolvePaperRevision: %w", err)
	}
	if has {
		return rev, nil
	}
	if id <= 0 {
		return nil, util.ErrNotExist
	}
	rev, has, err = db.Get[Revision](ctx, builder.Eq{"release_id": id, "repo_id": repoID})
	if err != nil {
		return nil, fmt.Errorf("ResolvePaperRevision: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return rev, nil
}

// GetPaperRevisionByVersion returns util.ErrNotExist when the repository has no such version.
func GetPaperRevisionByVersion(ctx context.Context, repoID int64, version int) (*Revision, error) {
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"repo_id": repoID, "version": version})
	if err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByVersion: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return rev, nil
}

// GetPaperRevisionByCommit returns util.ErrNotExist when no revision was published from the commit.
func GetPaperRevisionByCommit(ctx context.Context, repoID int64, commitID string) (*Revision, error) {
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"repo_id": repoID, "commit_id": commitID})
	if err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByCommit: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return rev, nil
}

// GetPaperRevisionByTag returns util.ErrNotExist when no revision has tagName.
func GetPaperRevisionByTag(ctx context.Context, repoID int64, tagName string) (*Revision, error) {
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"repo_id": repoID, "tag_name": tagName})
	if err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByTag: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return rev, nil
}

// GetLatestPaperRevision returns util.ErrNotExist when the repository has no published revisions.
func GetLatestPaperRevision(ctx context.Context, repoID int64) (*Revision, error) {
	var rev Revision
	has, err := db.GetEngine(ctx).Where(builder.Eq{"repo_id": repoID}).OrderBy("version DESC, id DESC").Get(&rev)
	if err != nil {
		return nil, fmt.Errorf("GetLatestPaperRevision: %w", err)
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return &rev, nil
}

// LoadPublishers populates the transient Publisher field on each revision.
func LoadPublishers(ctx context.Context, revs []*Revision) error {
	if len(revs) == 0 {
		return nil
	}
	idSet := make(container.Set[int64], len(revs))
	for _, rev := range revs {
		if rev.PublisherID > 0 {
			idSet.Add(rev.PublisherID)
		}
	}
	usersByID := make(map[int64]*user_model.User, len(idSet))
	if len(idSet) > 0 {
		users, err := user_model.GetUsersByIDs(ctx, idSet.Values())
		if err != nil {
			return fmt.Errorf("LoadPublishers: %w", err)
		}
		for _, u := range users {
			usersByID[u.ID] = u
		}
	}
	for _, rev := range revs {
		if rev.Publisher = usersByID[rev.PublisherID]; rev.Publisher == nil {
			rev.Publisher = user_model.NewGhostUser()
		}
	}
	return nil
}

// GetPaperRevisionVersions maps revision IDs to their version numbers.
func GetPaperRevisionVersions(ctx context.Context, revisionIDs []int64) (map[int64]int, error) {
	versions := make(map[int64]int, len(revisionIDs))
	if len(revisionIDs) == 0 {
		return versions, nil
	}
	var rows []*Revision
	if err := db.GetEngine(ctx).In("id", revisionIDs).Cols("id", "version").Find(&rows); err != nil {
		return nil, fmt.Errorf("GetPaperRevisionVersions: %w", err)
	}
	for _, row := range rows {
		versions[row.ID] = row.Version
	}
	return versions, nil
}

// CreatePaperRevision creates the next immutable revision for a repository, or returns the existing one for that commit.
func CreatePaperRevision(ctx context.Context, rev *Revision) (*Revision, error) {
	return db.WithTx2(ctx, func(ctx context.Context) (*Revision, error) {
		var existing Revision
		has, err := db.GetEngine(ctx).Where(builder.Eq{"repo_id": rev.RepoID, "commit_id": rev.CommitID}).Get(&existing)
		if err != nil {
			return nil, fmt.Errorf("CreatePaperRevision: %w", err)
		}
		if has {
			return &existing, nil
		}
		var latest int
		if _, err := db.GetEngine(ctx).Table("paper_revision").Where(builder.Eq{"repo_id": rev.RepoID}).Select("COALESCE(MAX(version), 0)").Get(&latest); err != nil {
			return nil, fmt.Errorf("CreatePaperRevision: %w", err)
		}
		now := timeutil.TimeStampNow()
		created := &Revision{
			RepoID:        rev.RepoID,
			Version:       latest + 1,
			ReleaseID:     0,
			TagName:       rev.TagName,
			Title:         rev.Title,
			Note:          rev.Note,
			CommitID:      rev.CommitID,
			PublisherID:   rev.PublisherID,
			Publisher:     rev.Publisher,
			PublishedUnix: util.IfZero(rev.PublishedUnix, now),
		}
		if err := db.Insert(ctx, created); err != nil {
			return nil, fmt.Errorf("CreatePaperRevision: %w", err)
		}
		return created, nil
	})
}
