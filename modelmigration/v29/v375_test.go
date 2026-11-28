// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v29

import (
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddPaperRevisionTable(t *testing.T) {
	type Release struct {
		ID            int64 `xorm:"pk autoincr"`
		RepoID        int64
		TagName       string
		Sha1          string
		IsTag         bool
		IsDraft       bool
		IsPrerelease  bool
		PublishedUnix int64
	}
	x, deferrable := migrationtest.PrepareTestEnv(t, 0, new(Release))
	defer deferrable()
	if x == nil || t.Failed() {
		return
	}

	sha := func(c string) string { return strings.Repeat(c, 40) }
	_, err := x.Insert(
		&Release{ID: 1, RepoID: 1, TagName: "paper-" + sha("b"), Sha1: sha("b"), PublishedUnix: 20},
		&Release{ID: 2, RepoID: 1, TagName: "v1.0", Sha1: sha("c"), PublishedUnix: 5},
		&Release{ID: 3, RepoID: 1, TagName: "paper-" + sha("a"), Sha1: sha("a"), PublishedUnix: 10},
		&Release{ID: 4, RepoID: 1, TagName: "paper-" + sha("d"), Sha1: sha("d"), IsDraft: true, PublishedUnix: 30},
		&Release{ID: 5, RepoID: 2, TagName: "paper-" + sha("e"), Sha1: sha("e"), PublishedUnix: 1},
	)
	require.NoError(t, err)
	require.NoError(t, AddPaperRevisionTable(t.Context(), x))

	type PaperRevision struct {
		RepoID    int64
		Version   int
		ReleaseID int64
	}
	var revisions []PaperRevision
	require.NoError(t, x.Table("paper_revision").Asc("repo_id", "version").Find(&revisions))
	assert.Equal(t, []PaperRevision{{1, 1, 3}, {1, 2, 1}, {2, 1, 5}}, revisions)
}
