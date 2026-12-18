// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modelmigration/migrationtest"

	"github.com/stretchr/testify/require"
)

func TestAddPaperManuscriptTables(t *testing.T) {
	x, cleanup := migrationtest.PrepareTestEnv(t, 0)
	defer cleanup()
	if x == nil || t.Failed() {
		return
	}
	require.NoError(t, AddPaperManuscriptTables(t.Context(), x))
	const manuscript = `INSERT INTO paper_manuscript (repo_id, revision_id, commit_id, title, abstract) VALUES (1, ?, 'abc', 'Title', '')`
	_, err := x.Exec(manuscript, 0)
	require.NoError(t, err)
	_, err = x.Exec(manuscript, 1)
	require.NoError(t, err)
	_, err = x.Exec(manuscript, 0)
	require.Error(t, err)

	const reference = `INSERT INTO paper_reference (manuscript_id, position, paper, version, relation, doi) VALUES (1, ?, '', '', '', '10.1000/abc')`
	_, err = x.Exec(reference, 1)
	require.NoError(t, err)
	_, err = x.Exec(reference, 2)
	require.NoError(t, err)
	_, err = x.Exec(reference, 1)
	require.Error(t, err)
}
