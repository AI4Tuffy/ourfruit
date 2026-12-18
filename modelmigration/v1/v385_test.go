// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddReferenceWorkKeys(t *testing.T) {
	type PaperRevision struct {
		ID     int64 `xorm:"pk"`
		RepoID int64
	}
	x, cleanup := migrationtest.PrepareTestEnv(t, 0, new(PaperRevision))
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	require.NoError(t, AddPaperManuscriptTables(t.Context(), x))
	_, err := x.Insert(&[]PaperRevision{{11, 7}, {12, 7}})
	require.NoError(t, err)
	_, err = x.Exec(`INSERT INTO paper_reference (manuscript_id, position, paper, version, relation, doi, cited_revision_id)
		VALUES (1, 1, 'old/path', 'v1', 'cites', '', 11),
		       (1, 2, 'new/path', 'v2', 'extends', '', 12),
		       (1, 3, '', '', '', 'https://doi.org/10.1000/Study', 0),
		       (1, 4, 'deleted/paper', '', '', '', 0)`)
	require.NoError(t, err)
	require.NoError(t, AddReferenceWorkKeys(t.Context(), x))
	var keys []string
	require.NoError(t, x.Table("paper_reference").Cols("work_key").Asc("position").Find(&keys))
	assert.Equal(t, []string{"paper:7", "paper:7", "doi:10.1000/study", ""}, keys)
}
