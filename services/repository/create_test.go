// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"os"
	"path/filepath"
	"testing"

	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitrepo"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitialLaTeXManuscript(t *testing.T) {
	const source = "\\documentclass{article}\r\n\\begin{document}\r\n  $E=mc^2$ % keep\r\n\\end{document}"
	dir := t.TempDir()
	repo := &repo_model.Repository{ObjectFormatName: git.Sha1ObjectFormat.Name()}
	require.NoError(t, prepareRepoCommit(t.Context(), repo, dir, CreateRepoOptions{
		PaperTitle: "A study", PaperBodyFormat: paper.BodyFormatLaTeX, PaperBody: source,
	}))
	raw, err := os.ReadFile(filepath.Join(dir, paper.ManuscriptPath))
	require.NoError(t, err)
	var meta paper.Metadata
	body, err := paper.ExtractManuscriptMetadata(raw, &meta)
	require.NoError(t, err)
	assert.Equal(t, "A study", meta.Title)
	assert.Equal(t, "latex", meta.BodyFormat)
	assert.Equal(t, source, string(body))
}

func TestCreateRepositoryDirectly(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())

	// a successful creating repository
	user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	testRepoName := "created-repo"
	t.Run("Success", func(t *testing.T) {
		createdRepo, err := CreateRepositoryDirectly(t.Context(), user2, user2, CreateRepoOptions{
			Name:          testRepoName,
			DefaultBranch: "custom-default",
		}, true)
		assert.NoError(t, err)
		assert.NotNil(t, createdRepo)

		exist, err := git.IsRepositoryExist(t.Context(), gitrepo.CodeRepoByName(user2.Name, createdRepo.Name))
		assert.NoError(t, err)
		assert.True(t, exist)

		branch, err := git.GetDefaultBranch(t.Context(), createdRepo)
		assert.NoError(t, err)
		assert.Equal(t, "custom-default", branch)

		unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerName: user2.Name, Name: createdRepo.Name})

		assert.NoError(t, git.ForceFastImport(t.Context(), createdRepo, []git.FastImportCommit{{
			Ref:   git.BranchPrefix + createdRepo.DefaultBranch,
			Files: []git.FastImportFile{{Path: "existing.txt"}},
		}}))
		tmpDir := t.TempDir()
		require.NoError(t, prepareRepoCommit(t.Context(), createdRepo, tmpDir, CreateRepoOptions{
			Readme: "Default", PaperTitle: "New study", PaperAuthors: []string{"Li", "Bell"},
			PaperAbstract: "Methods\r\nResults", PaperBody: "---\r\ntitle: body text\r\n---\r\n\r\n## Results\r\n",
		}))
		assert.NoFileExists(t, filepath.Join(tmpDir, "existing.txt"))
		raw, err := os.ReadFile(filepath.Join(tmpDir, paper.ManuscriptPath))
		require.NoError(t, err)
		meta, body, err := paper.SplitManuscriptForEdit(string(raw))
		require.NoError(t, err)
		assert.Equal(t, "New study", meta.Title)
		assert.Equal(t, []string{"Li", "Bell"}, meta.Authors)
		assert.Equal(t, "Methods\nResults", meta.Abstract)
		assert.NotContains(t, string(raw), "body_format:")
		assert.Equal(t, "\n---\ntitle: body text\n---\n\n## Results\n", body)

		err = DeleteRepositoryDirectly(t.Context(), createdRepo.ID)
		assert.NoError(t, err)
	})

	t.Run("Failure", func(t *testing.T) {
		// a failed creating because some mock data
		// create the repository directory so that the creation will fail after database record created.
		testFailureRepoName := testRepoName
		testFailureRepo := gitrepo.CodeRepoByName(user2.Name, testFailureRepoName)
		testFailurePath := gitrepo.RepoLocalPath(testFailureRepo)
		assert.NoError(t, os.MkdirAll(testFailurePath, os.ModePerm))

		createdRepo2, err := CreateRepositoryDirectly(t.Context(), user2, user2, CreateRepoOptions{
			Name: testFailureRepoName,
		}, true)
		assert.Nil(t, createdRepo2)
		assert.Error(t, err)

		// assert the cleanup is successful
		unittest.AssertNotExistsBean(t, &repo_model.Repository{OwnerName: user2.Name, Name: testFailureRepoName})

		exist, err := git.IsRepositoryExist(t.Context(), testFailureRepo)
		assert.NoError(t, err)
		assert.False(t, exist)
	})
}
