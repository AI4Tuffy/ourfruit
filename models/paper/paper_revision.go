// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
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

// IsPaperRevision reports whether rel is a published paper revision release.
func IsPaperRevision(rel *repo_model.Release) bool {
	return rel != nil && !rel.IsTag && !rel.IsDraft && IsPaperRevisionTag(rel.TagName)
}

// Revision marks a release as a published paper revision and pins its version number.
type Revision struct {
	ID          int64              `xorm:"pk autoincr"`
	RepoID      int64              `xorm:"UNIQUE(repo_version) NOT NULL"`
	Version     int                `xorm:"UNIQUE(repo_version) NOT NULL"`
	ReleaseID   int64              `xorm:"UNIQUE NOT NULL"`
	CommitID    string             `xorm:"VARCHAR(64) INDEX NOT NULL"`
	CreatedUnix timeutil.TimeStamp `xorm:"created"`
}

func (Revision) TableName() string { return "paper_revision" }

func init() {
	db.RegisterModel(new(Revision))
}

// RevisionReleaseIDs selects the release IDs of a repository's published revisions.
func RevisionReleaseIDs(repoID int64) *builder.Builder {
	return builder.Select("release_id").From("paper_revision").Where(builder.Eq{"repo_id": repoID})
}

// GetPaperRevisionByReleaseID returns util.ErrNotExist when the release is not a paper revision.
func GetPaperRevisionByReleaseID(ctx context.Context, releaseID int64) (*Revision, error) {
	rev, has, err := db.Get[Revision](ctx, builder.Eq{"release_id": releaseID})
	if err != nil {
		return nil, fmt.Errorf("GetPaperRevisionByReleaseID: %w", err)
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

// GetPaperRevisionVersions maps release IDs to their version numbers.
func GetPaperRevisionVersions(ctx context.Context, releaseIDs []int64) (map[int64]int, error) {
	versions := make(map[int64]int, len(releaseIDs))
	if len(releaseIDs) == 0 {
		return versions, nil
	}
	var rows []*Revision
	if err := db.GetEngine(ctx).In("release_id", releaseIDs).Cols("release_id", "version").Find(&rows); err != nil {
		return nil, fmt.Errorf("GetPaperRevisionVersions: %w", err)
	}
	for _, row := range rows {
		versions[row.ReleaseID] = row.Version
	}
	return versions, nil
}

// AddPaperRevision registers rel as the next version of its repository, or returns its existing registration.
func AddPaperRevision(ctx context.Context, rel *repo_model.Release) (*Revision, error) {
	return db.WithTx2(ctx, func(ctx context.Context) (*Revision, error) {
		if existing, err := GetPaperRevisionByReleaseID(ctx, rel.ID); !errors.Is(err, util.ErrNotExist) {
			return existing, err
		}
		var latest int
		if _, err := db.GetEngine(ctx).Table("paper_revision").Where(builder.Eq{"repo_id": rel.RepoID}).Select("COALESCE(MAX(version), 0)").Get(&latest); err != nil {
			return nil, fmt.Errorf("AddPaperRevision: %w", err)
		}
		rev := &Revision{RepoID: rel.RepoID, Version: latest + 1, ReleaseID: rel.ID, CommitID: rel.Sha1}
		if err := db.Insert(ctx, rev); err != nil {
			return nil, fmt.Errorf("AddPaperRevision: %w", err)
		}
		return rev, nil
	})
}
