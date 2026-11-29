// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
)

// DecouplePaperRevisionFromRelease copies release metadata onto paper_revision, remaps references
// from legacy release IDs to paper_revision IDs, and moves AutoPublishOnMerge to unit TypeCode (1).
func DecouplePaperRevisionFromRelease(_ context.Context, x base.EngineMigration) error {
	type PaperRevision struct {
		ID            int64              `xorm:"pk autoincr"`
		RepoID        int64              `xorm:"UNIQUE(repo_version) NOT NULL"`
		Version       int                `xorm:"UNIQUE(repo_version) NOT NULL"`
		ReleaseID     int64              `xorm:"INDEX NOT NULL DEFAULT 0"`
		TagName       string             `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
		Title         string             `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
		Note          string             `xorm:"TEXT"`
		CommitID      string             `xorm:"VARCHAR(64) INDEX NOT NULL"`
		PublisherID   int64              `xorm:"INDEX NOT NULL DEFAULT 0"`
		PublishedUnix timeutil.TimeStamp `xorm:"INDEX NOT NULL DEFAULT 0"`
		CreatedUnix   timeutil.TimeStamp `xorm:"created"`
	}

	if err := x.Sync(new(PaperRevision)); err != nil {
		return fmt.Errorf("DecouplePaperRevisionFromRelease: sync: %w", err)
	}
	if err := base.RecreateTables(new(PaperRevision))(x); err != nil {
		return fmt.Errorf("DecouplePaperRevisionFromRelease: recreate: %w", err)
	}

	if err := backfillPaperRevisionsAndRemapIDs(x); err != nil {
		return fmt.Errorf("DecouplePaperRevisionFromRelease: %w", err)
	}
	if err := migrateReleaseUnitConfig(x); err != nil {
		return fmt.Errorf("DecouplePaperRevisionFromRelease: %w", err)
	}
	return nil
}

func backfillPaperRevisionsAndRemapIDs(x base.EngineMigration) error {
	hasRelease, err := x.IsTableExist("release")
	if err != nil {
		return err
	}
	if !hasRelease {
		return nil
	}

	type releaseRow struct {
		ID            int64
		RepoID        int64
		PublisherID   int64
		TagName       string
		Title         string
		Sha1          string
		Note          string
		IsDraft       bool
		IsPrerelease  bool
		IsTag         bool
		PublishedUnix timeutil.TimeStamp
		CreatedUnix   timeutil.TimeStamp
	}
	var releases []*releaseRow
	if err := x.Table("release").Asc("repo_id", "published_unix", "id").Find(&releases); err != nil {
		return err
	}
	relByID := make(map[int64]*releaseRow, len(releases))
	for _, rel := range releases {
		relByID[rel.ID] = rel
	}

	type revRow struct {
		ID            int64
		RepoID        int64
		Version       int
		ReleaseID     int64
		TagName       string
		Title         string
		Note          string
		CommitID      string
		PublisherID   int64
		PublishedUnix timeutil.TimeStamp
		CreatedUnix   timeutil.TimeStamp
	}
	var existing []*revRow
	if err := x.Table("paper_revision").Find(&existing); err != nil {
		return err
	}

	maxVersion := make(map[int64]int)
	oldToNew := make(map[int64]int64, len(existing))
	for _, rev := range existing {
		if rev.Version > maxVersion[rev.RepoID] {
			maxVersion[rev.RepoID] = rev.Version
		}
		if rev.ReleaseID <= 0 {
			continue
		}
		oldToNew[rev.ReleaseID] = rev.ID
		rel, ok := relByID[rev.ReleaseID]
		if !ok {
			continue
		}
		published := rel.PublishedUnix
		if published == 0 {
			published = rel.CreatedUnix
		}
		if _, err := x.Exec(
			"UPDATE `paper_revision` SET `tag_name` = ?, `title` = ?, `note` = ?, `publisher_id` = ?, `published_unix` = ? WHERE `id` = ?",
			rel.TagName, rel.Title, rel.Note, rel.PublisherID, published, rev.ID,
		); err != nil {
			return err
		}
	}

	// Insert any published paper-* releases that were not yet registered in paper_revision.
	var missing []*revRow
	for _, rel := range releases {
		if _, exists := oldToNew[rel.ID]; exists {
			continue
		}
		if rel.IsTag || rel.IsDraft || rel.IsPrerelease || rel.Sha1 == "" || !paperRevisionTagPattern.MatchString(strings.ToLower(rel.TagName)) {
			continue
		}
		maxVersion[rel.RepoID]++
		published := rel.PublishedUnix
		if published == 0 {
			published = rel.CreatedUnix
		}
		missing = append(missing, &revRow{
			RepoID:        rel.RepoID,
			Version:       maxVersion[rel.RepoID],
			ReleaseID:     rel.ID,
			TagName:       rel.TagName,
			Title:         rel.Title,
			Note:          rel.Note,
			CommitID:      rel.Sha1,
			PublisherID:   rel.PublisherID,
			PublishedUnix: published,
			CreatedUnix:   published,
		})
	}
	for chunk := range slices.Chunk(missing, 500) {
		if _, err := x.Table("paper_revision").NoAutoTime().Insert(chunk); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		existing = nil
		if err := x.Table("paper_revision").Cols("id", "release_id").Find(&existing); err != nil {
			return err
		}
		for _, rev := range existing {
			if rev.ReleaseID > 0 {
				oldToNew[rev.ReleaseID] = rev.ID
			}
		}
	}
	return remapLegacyReleaseIDs(x, oldToNew)
}

func remapLegacyReleaseIDs(x base.EngineMigration, oldToNew map[int64]int64) error {
	sess := x.NewSession()
	defer sess.Close()
	if err := sess.Begin(); err != nil {
		return err
	}

	// Two-phase negative swap avoids chaining (1->2 then 2->3) and UNIQUE(s) collisions.
	if has, err := x.IsTableExist("paper_citation"); err != nil {
		return err
	} else if has {
		for oldID, newID := range oldToNew {
			if _, err := sess.Exec("UPDATE `paper_citation` SET `release_id` = ? WHERE `release_id` = ?", -newID, oldID); err != nil {
				return err
			}
			if _, err := sess.Exec("UPDATE `paper_citation` SET `cited_release_id` = ? WHERE `cited_release_id` = ?", -newID, oldID); err != nil {
				return err
			}
		}
		if _, err := sess.Exec("UPDATE `paper_citation` SET `release_id` = -`release_id` WHERE `release_id` < 0"); err != nil {
			return err
		}
		if _, err := sess.Exec("UPDATE `paper_citation` SET `cited_release_id` = -`cited_release_id` WHERE `cited_release_id` < 0"); err != nil {
			return err
		}
	}

	if has, err := x.IsTableExist("paper_metadata"); err != nil {
		return err
	} else if has {
		for oldID, newID := range oldToNew {
			if _, err := sess.Exec("UPDATE `paper_metadata` SET `latest_revision_id` = ? WHERE `latest_revision_id` = ?", -newID, oldID); err != nil {
				return err
			}
		}
		if _, err := sess.Exec("UPDATE `paper_metadata` SET `latest_revision_id` = -`latest_revision_id` WHERE `latest_revision_id` < 0"); err != nil {
			return err
		}
	}

	if has, err := x.IsTableExist("attachment"); err != nil {
		return err
	} else if has {
		for oldID, newID := range oldToNew {
			if _, err := sess.Exec("UPDATE `attachment` SET `release_id` = ? WHERE `release_id` = ?", -newID, oldID); err != nil {
				return err
			}
		}
		// attachments of non-paper releases would otherwise resolve to an unrelated paper_revision with the same ID
		if _, err := sess.Exec("UPDATE `attachment` SET `release_id` = 0 WHERE `release_id` > 0"); err != nil {
			return err
		}
		if _, err := sess.Exec("UPDATE `attachment` SET `release_id` = -`release_id` WHERE `release_id` < 0"); err != nil {
			return err
		}
	}

	return sess.Commit()
}

func migrateReleaseUnitConfig(x base.EngineMigration) error {
	if has, err := x.IsTableExist("repo_unit"); err != nil {
		return err
	} else if has {
		type releaseUnitCfg struct {
			AutoPublishOnMerge       bool
			AutoPublishEnabledByID   int64
			AutoPublishEnabledByName string
		}
		type unitRow struct {
			ID     int64
			RepoID int64
			Config string
		}
		var rows []*unitRow
		if err := x.Table("repo_unit").Where("`type` = ?", 4).Cols("id", "repo_id", "config").Find(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.Config == "" || row.Config == "null" {
				continue
			}
			var src releaseUnitCfg
			if err := json.Unmarshal([]byte(row.Config), &src); err != nil {
				continue
			}
			if !src.AutoPublishOnMerge && src.AutoPublishEnabledByID == 0 && src.AutoPublishEnabledByName == "" {
				continue
			}
			var codeRow unitRow
			hasCode, err := x.Table("repo_unit").Where("`repo_id` = ? AND `type` = ?", row.RepoID, 1).Cols("id", "repo_id", "config").Get(&codeRow)
			if err != nil {
				return err
			}
			if !hasCode {
				continue
			}
			dst := map[string]any{}
			if codeRow.Config != "" && codeRow.Config != "null" {
				_ = json.Unmarshal([]byte(codeRow.Config), &dst)
			}
			dst["AutoPublishOnMerge"] = src.AutoPublishOnMerge
			dst["AutoPublishEnabledByID"] = src.AutoPublishEnabledByID
			dst["AutoPublishEnabledByName"] = src.AutoPublishEnabledByName
			raw, err := json.Marshal(dst)
			if err != nil {
				return err
			}
			if _, err := x.Exec("UPDATE `repo_unit` SET `config` = ? WHERE `id` = ?", string(raw), codeRow.ID); err != nil {
				return err
			}
		}
		if _, err := x.Exec("DELETE FROM `repo_unit` WHERE `type` = ?", 4); err != nil {
			return err
		}
	}

	if has, err := x.IsTableExist("team_unit"); err != nil {
		return err
	} else if has {
		if _, err := x.Exec("DELETE FROM `team_unit` WHERE `type` = ?", 4); err != nil {
			return err
		}
	}
	return nil
}
