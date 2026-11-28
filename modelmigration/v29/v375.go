// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
)

var paperRevisionTagPattern = regexp.MustCompile(`^paper-([0-9a-f]{40}|[0-9a-f]{64})$`)

// AddPaperRevisionTable numbers the existing published paper revisions so other releases stop counting as revisions.
func AddPaperRevisionTable(_ context.Context, x base.EngineMigration) error {
	type PaperRevision struct {
		ID          int64              `xorm:"pk autoincr"`
		RepoID      int64              `xorm:"UNIQUE(repo_version) NOT NULL"`
		Version     int                `xorm:"UNIQUE(repo_version) NOT NULL"`
		ReleaseID   int64              `xorm:"UNIQUE NOT NULL"`
		CommitID    string             `xorm:"VARCHAR(64) INDEX NOT NULL"`
		CreatedUnix timeutil.TimeStamp `xorm:"created"`
	}
	if err := x.Sync(new(PaperRevision)); err != nil {
		return err
	}

	type Release struct {
		ID            int64
		RepoID        int64
		TagName       string
		Sha1          string
		PublishedUnix timeutil.TimeStamp
	}
	var releases []*Release
	if err := x.Table("release").Where("is_tag = ? AND is_draft = ? AND is_prerelease = ? AND sha1 <> ''", false, false, false).
		And("tag_name LIKE ?", "paper-%").Asc("repo_id", "published_unix", "id").Find(&releases); err != nil {
		return err
	}
	versions := map[int64]int{}
	revisions := make([]*PaperRevision, 0, len(releases))
	for _, rel := range releases {
		if !paperRevisionTagPattern.MatchString(strings.ToLower(rel.TagName)) {
			continue
		}
		versions[rel.RepoID]++
		revisions = append(revisions, &PaperRevision{
			RepoID: rel.RepoID, Version: versions[rel.RepoID], ReleaseID: rel.ID, CommitID: rel.Sha1, CreatedUnix: rel.PublishedUnix,
		})
	}
	for chunk := range slices.Chunk(revisions, 500) {
		if _, err := x.NoAutoTime().Insert(chunk); err != nil {
			return err
		}
	}
	return nil
}
