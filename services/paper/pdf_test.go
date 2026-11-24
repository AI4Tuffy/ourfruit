// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	actions_model "github.com/AI4Tuffy/ourfruit/models/actions"
	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/storage"
	"github.com/AI4Tuffy/ourfruit/modules/test"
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
		src, err := ResolvePaperPDF(t.Context(), repo, gitRepo, head, false)
		require.NoError(t, err)
		require.NotNil(t, src)
		assert.Equal(t, "git", src.Kind)
		assert.Equal(t, head.ID.String(), src.CommitSHA)

		rc, size, err := OpenPaperPDF(t.Context(), repo, gitRepo, src)
		require.NoError(t, err)
		defer rc.Close()
		got, err := io.ReadAll(rc)
		require.NoError(t, err)
		assert.Equal(t, "%PDF-1.4\ncommitted-pdf\n", string(got))
		assert.Equal(t, int64(len(got)), size)
	})

	t.Run("ActionsV4ArtifactPDF", func(t *testing.T) {
		defer test.MockVariableValue(&setting.Actions.Enabled, true)()
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: Built PDF Paper\n---\nBody\n",
		})

		require.NoError(t, repo.LoadUnits(t.Context()))
		hasActions := repo.UnitEnabled(t.Context(), unit.TypeActions)
		if !hasActions {
			require.NoError(t, db.Insert(t.Context(), &repo_model.RepoUnit{RepoID: repo.ID, Type: unit.TypeActions}))
			repo.Units = nil
		}

		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		fw, err := zw.Create("nested/paper.pdf")
		require.NoError(t, err)
		pdfPayload := []byte("%PDF-1.7\nrunner-artifact\n")
		_, err = fw.Write(pdfPayload)
		require.NoError(t, err)
		require.NoError(t, zw.Close())

		storagePath := "test/paper-pdf-v4.zip"
		_, err = storage.ActionsArtifacts.Save(storagePath, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		require.NoError(t, err)
		t.Cleanup(func() { _ = storage.ActionsArtifacts.Delete(storagePath) })

		art := &actions_model.ActionArtifact{
			RunID:                 9001,
			RunAttemptID:          1,
			RepoID:                repo.ID,
			CommitSHA:             head.ID.String(),
			StoragePath:           storagePath,
			FileSize:              int64(buf.Len()),
			FileCompressedSize:    int64(buf.Len()),
			ContentEncodingOrType: actions_model.ContentTypeZip,
			ArtifactName:          PDFArtifactName,
			ArtifactPath:          "paper-pdf.zip",
			Status:                actions_model.ArtifactStatusUploadConfirmed,
		}
		require.NoError(t, db.Insert(t.Context(), art))

		// Actions permission false skips artifact resolution.
		hiddenSrc, err := ResolvePaperPDF(t.Context(), repo, gitRepo, head, false)
		require.ErrorIs(t, err, util.ErrNotExist)
		assert.Nil(t, hiddenSrc)

		// Actions permission true resolves artifact and streams uncompressed PDF bytes.
		src, err := ResolvePaperPDF(t.Context(), repo, gitRepo, head, true)
		require.NoError(t, err)
		require.NotNil(t, src)
		assert.Equal(t, "artifact", src.Kind)
		assert.Equal(t, art.ID, src.ArtifactID)
		assert.Equal(t, int64(len(pdfPayload)), src.Size)

		rc, size, err := OpenPaperPDF(t.Context(), repo, gitRepo, src)
		require.NoError(t, err)
		defer rc.Close()
		got, err := io.ReadAll(rc)
		require.NoError(t, err)
		assert.Equal(t, pdfPayload, got)
		assert.Equal(t, int64(len(pdfPayload)), size)
	})
}
