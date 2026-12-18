// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"

	"xorm.io/builder"
)

// Metadata indexes manuscript metadata and latest published revision state for explore search.
type Metadata struct {
	ID                  int64              `xorm:"pk autoincr"`
	RepoID              int64              `xorm:"UNIQUE NOT NULL"`
	Title               string             `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
	LowerTitle          string             `xorm:"VARCHAR(255) INDEX NOT NULL DEFAULT ''"`
	Authors             []string           `xorm:"JSON TEXT"`
	LowerAuthors        string             `xorm:"TEXT"`
	Abstract            string             `xorm:"TEXT"`
	LatestRevisionID    int64              `xorm:"INDEX NOT NULL DEFAULT 0"`
	LatestPublishedUnix timeutil.TimeStamp `xorm:"INDEX NOT NULL DEFAULT 0"`
	FirstPublishedUnix  timeutil.TimeStamp `xorm:"NOT NULL DEFAULT 0"`
	UpdatedUnix         timeutil.TimeStamp `xorm:"updated"`
}

func (Metadata) TableName() string { return "paper_metadata" }

func init() {
	db.RegisterModel(new(Metadata))
}

func UpsertPaperMetadata(ctx context.Context, meta *Metadata) error {
	if meta == nil || meta.RepoID <= 0 {
		return nil
	}
	if meta.Authors == nil {
		meta.Authors = []string{}
	}
	return db.WithTx(ctx, func(ctx context.Context) error {
		sess := db.GetEngine(ctx)
		var existing Metadata
		has, err := sess.Where(builder.Eq{"repo_id": meta.RepoID}).Get(&existing)
		if err != nil {
			return fmt.Errorf("UpsertPaperMetadata: %w", err)
		}
		if has {
			meta.ID = existing.ID
			_, err = sess.ID(existing.ID).AllCols().Update(meta)
			if err != nil {
				return fmt.Errorf("UpsertPaperMetadata: %w", err)
			}
			return nil
		}
		if _, err := sess.Insert(meta); err != nil {
			return fmt.Errorf("UpsertPaperMetadata: %w", err)
		}
		return nil
	})
}

func GetPaperMetadataByRepoIDs(ctx context.Context, repoIDs []int64) (map[int64]*Metadata, error) {
	result := make(map[int64]*Metadata, len(repoIDs))
	if len(repoIDs) == 0 {
		return result, nil
	}
	var rows []*Metadata
	if err := db.GetEngine(ctx).In("repo_id", repoIDs).Find(&rows); err != nil {
		return nil, fmt.Errorf("GetPaperMetadataByRepoIDs: %w", err)
	}
	for _, row := range rows {
		result[row.RepoID] = row
	}
	return result, nil
}

func DeletePaperMetadataByRepoID(ctx context.Context, repoID int64) error {
	if repoID <= 0 {
		return nil
	}
	if _, err := db.GetEngine(ctx).Where(builder.Eq{"repo_id": repoID}).Delete(new(Metadata)); err != nil {
		return fmt.Errorf("DeletePaperMetadataByRepoID: %w", err)
	}
	return nil
}

// FindPublishedPaperTopics lists the topics most used by published papers visible to doer, ownerID 0 covers all owners and an empty keyword all topics.
func FindPublishedPaperTopics(ctx context.Context, doer *user_model.User, ownerID int64, keyword string, limit int) ([]string, error) {
	published := builder.Select("repo_id").From("paper_metadata").Where(builder.Gt{"latest_revision_id": 0})
	cond := builder.In("repo_topic.repo_id", published).And(builder.In("repo_topic.repo_id", accessibleRepoIDs(doer)))
	if ownerID > 0 {
		cond = cond.And(builder.In("repo_topic.repo_id", builder.Select("id").From("repository").Where(builder.Eq{"owner_id": ownerID})))
	}
	if keyword != "" {
		cond = cond.And(builder.Like{"topic.name", strings.ToLower(keyword)})
	}
	var names []string
	err := db.GetEngine(ctx).Table("topic").Join("INNER", "repo_topic", "repo_topic.topic_id = topic.id").
		Where(cond).GroupBy("topic.id, topic.name").OrderBy("COUNT(*) DESC, topic.name ASC").Limit(limit).Cols("topic.name").Find(&names)
	if err != nil {
		return nil, fmt.Errorf("FindPublishedPaperTopics: %w", err)
	}
	return names, nil
}
