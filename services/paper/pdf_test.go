// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"io"
	"testing"

	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveAndOpenPaperPDF(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	t.Run("CommittedPDF", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md":  "---\ntitle: PDF Paper\n---\nBody\n",
			"paper.pdf": "%PDF-1.4\ncommitted-pdf\n",
		})
		src, err := ResolvePaperPDF(t.Context(), repo, gitRepo, head)
		require.NoError(t, err)
		require.NotNil(t, src)
		assert.Equal(t, PDFSourceGit, src.Kind)
		assert.Equal(t, head.ID.String(), src.CommitSHA)

		rc, size, err := OpenPaperPDF(t.Context(), repo, gitRepo, src)
		require.NoError(t, err)
		defer rc.Close()
		got, err := io.ReadAll(rc)
		require.NoError(t, err)
		assert.Equal(t, "%PDF-1.4\ncommitted-pdf\n", string(got))
		assert.Equal(t, int64(len(got)), size)
	})

	t.Run("MissingPDF", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: No PDF Paper\n---\nBody\n",
		})
		src, err := ResolvePaperPDF(t.Context(), repo, gitRepo, head)
		require.ErrorIs(t, err, util.ErrNotExist)
		assert.Nil(t, src)
	})
}
