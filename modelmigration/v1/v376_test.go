// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecouplePaperRevisionFromRelease(t *testing.T) {
	type PaperRevision struct {
		ID          int64              `xorm:"pk autoincr"`
		RepoID      int64              `xorm:"UNIQUE(repo_version) NOT NULL"`
		Version     int                `xorm:"UNIQUE(repo_version) NOT NULL"`
		ReleaseID   int64              `xorm:"UNIQUE NOT NULL"`
		CommitID    string             `xorm:"VARCHAR(64) INDEX NOT NULL"`
		CreatedUnix timeutil.TimeStamp `xorm:"created"`
	}
	type Release struct {
		ID            int64 `xorm:"pk autoincr"`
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
	type PaperCitation struct {
		ID             int64 `xorm:"pk autoincr"`
		RepoID         int64
		ReleaseID      int64 `xorm:"UNIQUE(s) NOT NULL"`
		CitedRepoID    int64
		CitedReleaseID int64 `xorm:"UNIQUE(s) NOT NULL"`
		Relation       string
	}
	type PaperMetadata struct {
		ID               int64 `xorm:"pk autoincr"`
		RepoID           int64
		LatestRevisionID int64
	}
	type Attachment struct {
		ID        int64 `xorm:"pk autoincr"`
		UUID      string
		ReleaseID int64
	}
	type RepoUnit struct {
		ID     int64 `xorm:"pk autoincr"`
		RepoID int64
		Type   int
		Config string `xorm:"TEXT"`
	}
	type TeamUnit struct {
		ID   int64 `xorm:"pk autoincr"`
		Type int
	}

	x, deferrable := migrationtest.PrepareTestEnv(t, 0,
		new(PaperRevision),
		new(Release),
		new(PaperCitation),
		new(PaperMetadata),
		new(Attachment),
		new(RepoUnit),
		new(TeamUnit),
	)
	defer deferrable()
	if x == nil || t.Failed() {
		return
	}

	sha := func(c string) string { return strings.Repeat(c, 40) }
	_, err := x.NoAutoTime().Insert(
		&Release{ID: 10, RepoID: 1, PublisherID: 2, TagName: "paper-" + sha("a"), Title: "Paper A v1", Sha1: sha("a"), Note: "n1", PublishedUnix: 100},
		&Release{ID: 1, RepoID: 2, PublisherID: 3, TagName: "paper-" + sha("b"), Title: "Paper B v1", Sha1: sha("b"), Note: "n2", PublishedUnix: 200},
		&Release{ID: 20, RepoID: 1, PublisherID: 2, TagName: "paper-" + sha("c"), Title: "Paper A v2", Sha1: sha("c"), Note: "n3", PublishedUnix: 300},
		&Release{ID: 21, RepoID: 1, PublisherID: 2, TagName: "v1.0", Title: "Normal Tag", Sha1: sha("d"), IsTag: true, PublishedUnix: 50},
		// Swap IDs (rev 1 <-> rel 10, rev 10 <-> rel 1) to verify collision-free remapping.
		&PaperRevision{ID: 1, RepoID: 1, Version: 1, ReleaseID: 10, CommitID: sha("a"), CreatedUnix: 100},
		&PaperRevision{ID: 10, RepoID: 2, Version: 1, ReleaseID: 1, CommitID: sha("b"), CreatedUnix: 200},
		&PaperCitation{ID: 1, RepoID: 1, ReleaseID: 10, CitedRepoID: 2, CitedReleaseID: 1, Relation: "cites"},
		&PaperCitation{ID: 2, RepoID: 2, ReleaseID: 1, CitedRepoID: 1, CitedReleaseID: 10, Relation: "extends"},
		&PaperMetadata{ID: 1, RepoID: 1, LatestRevisionID: 10},
		&PaperMetadata{ID: 2, RepoID: 2, LatestRevisionID: 1},
		&Attachment{ID: 1, UUID: "pdf-a", ReleaseID: 10},
		&Attachment{ID: 2, UUID: "pdf-b", ReleaseID: 1},
		&Attachment{ID: 3, UUID: "tag-asset", ReleaseID: 21},
		&RepoUnit{ID: 1, RepoID: 1, Type: 1, Config: "{}"},
		&RepoUnit{ID: 2, RepoID: 1, Type: 4, Config: `{"AutoPublishOnMerge":true,"AutoPublishEnabledByID":2,"AutoPublishEnabledByName":"alice"}`},
		&TeamUnit{ID: 1, Type: 1},
		&TeamUnit{ID: 2, Type: 4},
	)
	require.NoError(t, err)

	require.NoError(t, DecouplePaperRevisionFromRelease(t.Context(), x))

	type migratedRevision struct {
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
	}
	var revs []migratedRevision
	require.NoError(t, x.Table("paper_revision").Asc("repo_id", "version").Find(&revs))
	require.Len(t, revs, 3)

	assert.Equal(t, migratedRevision{
		ID: 1, RepoID: 1, Version: 1, ReleaseID: 10,
		TagName: "paper-" + sha("a"), Title: "Paper A v1", Note: "n1",
		CommitID: sha("a"), PublisherID: 2, PublishedUnix: 100,
	}, revs[0])
	assert.Equal(t, int64(1), revs[1].RepoID)
	assert.Equal(t, 2, revs[1].Version)
	assert.Equal(t, int64(20), revs[1].ReleaseID)
	assert.Equal(t, "Paper A v2", revs[1].Title)
	assert.Equal(t, migratedRevision{
		ID: 10, RepoID: 2, Version: 1, ReleaseID: 1,
		TagName: "paper-" + sha("b"), Title: "Paper B v1", Note: "n2",
		CommitID: sha("b"), PublisherID: 3, PublishedUnix: 200,
	}, revs[2])

	var citations []PaperCitation
	require.NoError(t, x.Table("paper_citation").Asc("id").Find(&citations))
	require.Len(t, citations, 2)
	assert.Equal(t, int64(1), citations[0].ReleaseID)
	assert.Equal(t, int64(10), citations[0].CitedReleaseID)
	assert.Equal(t, int64(10), citations[1].ReleaseID)
	assert.Equal(t, int64(1), citations[1].CitedReleaseID)

	var metas []PaperMetadata
	require.NoError(t, x.Table("paper_metadata").Asc("id").Find(&metas))
	assert.Equal(t, int64(1), metas[0].LatestRevisionID)
	assert.Equal(t, int64(10), metas[1].LatestRevisionID)

	var attachments []Attachment
	require.NoError(t, x.Table("attachment").Asc("id").Find(&attachments))
	assert.Equal(t, int64(1), attachments[0].ReleaseID)
	assert.Equal(t, int64(10), attachments[1].ReleaseID)
	assert.Zero(t, attachments[2].ReleaseID)

	var codeUnit RepoUnit
	has, err := x.Table("repo_unit").Where("`repo_id` = ? AND `type` = ?", 1, 1).Get(&codeUnit)
	require.NoError(t, err)
	require.True(t, has)
	var cfg struct {
		AutoPublishOnMerge       bool
		AutoPublishEnabledByID   int64
		AutoPublishEnabledByName string
	}
	require.NoError(t, json.Unmarshal([]byte(codeUnit.Config), &cfg))
	assert.True(t, cfg.AutoPublishOnMerge)
	assert.Equal(t, int64(2), cfg.AutoPublishEnabledByID)
	assert.Equal(t, "alice", cfg.AutoPublishEnabledByName)

	relUnitsCnt, err := x.Table("repo_unit").Where("`type` = ?", 4).Count()
	require.NoError(t, err)
	assert.Zero(t, relUnitsCnt)
	teamRelUnitsCnt, err := x.Table("team_unit").Where("`type` = ?", 4).Count()
	require.NoError(t, err)
	assert.Zero(t, teamRelUnitsCnt)

	// Verify old UNIQUE constraint on release_id was dropped: multiple new rows with ReleaseID=0 must succeed.
	_, err = x.Exec(
		"INSERT INTO `paper_revision` (`repo_id`, `version`, `release_id`, `commit_id`) VALUES (?, ?, ?, ?), (?, ?, ?, ?)",
		1, 3, 0, sha("e"),
		2, 2, 0, sha("f"),
	)
	require.NoError(t, err)
}
