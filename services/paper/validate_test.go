// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m)
}

func commitPaperTree(t *testing.T, files map[string]string) (*git.Repository, *git.Commit) {
	t.Helper()
	repoDir := t.TempDir()
	_, _, initErr := gitcmd.NewCommand("init", "-b", "main").WithDir(repoDir).RunStdString(t.Context())
	require.NoError(t, initErr)
	for rel, content := range files {
		full := filepath.Join(repoDir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
	}
	_, _, addErr := gitcmd.NewCommand("add", "-A").WithDir(repoDir).RunStdString(t.Context())
	require.NoError(t, addErr)
	_, _, commitErr := gitcmd.NewCommand(
		"-c", "user.name=Test", "-c", "user.email=test@example.com",
		"commit", "-m", "init paper",
	).WithDir(repoDir).RunStdString(t.Context())
	require.NoError(t, commitErr)
	sha, _, revErr := gitcmd.NewCommand("rev-parse", "HEAD").WithDir(repoDir).RunStdString(t.Context())
	require.NoError(t, revErr)

	gitRepo, err := git.OpenRepositoryLocal(t.Context(), repoDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = gitRepo.Close() })

	head, err := gitRepo.GetCommit(t.Context(), strings.TrimSpace(sha))
	require.NoError(t, err)
	return gitRepo, head
}

func TestResolveLocalAssetPath(t *testing.T) {
	cases := []struct {
		raw     string
		cleaned string
		isLocal bool
	}{
		{"figures/fig1.png", "figures/fig1.png", true},
		{"./figures/fig%201.png?v=1#top", "figures/fig 1.png", true},
		{"../secret.png", "../secret.png", true},
		{"https://example.com/a.png", "", false},
		{"mailto:user@example.com", "", false},
		{"data:image/png;base64,abc", "", false},
		{"#section-2", "", false},
		{"/assets/logo.png", "", false},
	}
	for _, tc := range cases {
		cleaned, isLocal := resolveLocalAssetPath(tc.raw)
		assert.Equal(t, tc.isLocal, isLocal, tc.raw)
		assert.Equal(t, tc.cleaned, cleaned, tc.raw)
	}
}

func TestValidateManuscript(t *testing.T) {
	t.Run("MultiFile", func(t *testing.T) {
		files, err := SplitFiles(Metadata{Title: "Study", Abstract: "Summary", Authors: []string{"Ignored"}}, "Body")
		require.NoError(t, err)
		assert.NotContains(t, files["paper.yaml"], "authors")
		assert.Equal(t, "Body", files["paper.md"])
		check := func(valid bool) {
			t.Helper()
			repo, head := commitPaperTree(t, files)
			res, err := ValidateManuscript(t.Context(), repo, head, 1024)
			require.NoError(t, err)
			assert.Equal(t, valid, res.Valid)
			assert.True(t, res.Metadata.MultiFile)
			assert.Empty(t, res.Metadata.Authors)
			if valid {
				assert.Empty(t, res.Issues)
			} else {
				require.NotEmpty(t, res.Issues)
				assert.Equal(t, "invalid_files", res.Issues[0].Code)
			}
		}
		check(true)
		files["paper.yaml"] += "authors: [Ignored]\n"
		check(false)
		delete(files, "paper.yaml")
		check(false)
		files["paper.yaml"] = "title: Study"
		delete(files, "references.yaml")
		check(false)
		files["references.yaml"] = "- doi: missing"
		check(false)
	})

	t.Run("Valid", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: Empirical Study\nauthors: [Ada]\nabstract: Test data\n---\n" +
				"![Figure 1](figures/fig1.png?raw=1#fig1)\n" +
				"<img src=\"./figures/fig2.svg\" alt=\"Figure 2\">\n" +
				"[Dataset](materials/data.csv)\n" +
				"[External](https://example.org/ref)\n" +
				"[Methods](#methods)\n",
			"figures/fig1.png":   "png-bytes",
			"figures/fig2.svg":   "<svg/>",
			"materials/data.csv": "a,b\n1,2\n",
		})
		res, err := ValidateManuscript(t.Context(), gitRepo, head, 1024*1024)
		require.NoError(t, err)
		assert.True(t, res.Valid)
		assert.Empty(t, res.Issues)
		assert.Equal(t, "Empirical Study", res.Metadata.Title)
	})

	t.Run("DuplicateReferences", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: Study\nauthors: [Ada]\nabstract: Text\nreferences:\n" +
				"  - arxiv: 2301.12345v1\n  - arxiv: 2301.12345v2\n  - doi: 10.48550/arXiv.2301.12345v1\n---\nBody",
		})
		res, err := ValidateManuscript(t.Context(), gitRepo, head, 1024)
		require.NoError(t, err)
		assert.False(t, res.Valid)
		require.Len(t, res.Issues, 1)
		assert.Equal(t, "duplicate_reference", res.Issues[0].Code)
		assert.Equal(t, 3, res.Issues[0].Reference)
		assert.Equal(t, 1, res.Issues[0].DuplicateOf)
	})

	t.Run("MissingImageAndHTMLImage", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: Study\nauthors: [Ada]\nabstract: Test data\n---\n![Fig](figures/missing.png)\n<img src=\"figures/missing-html.png\">\n",
		})
		res, err := ValidateManuscript(t.Context(), gitRepo, head, 1024*1024)
		require.NoError(t, err)
		assert.False(t, res.Valid)
		require.Len(t, res.Issues, 2)
		assert.Equal(t, "missing_image", res.Issues[0].Code)
		assert.Equal(t, "figures/missing.png", res.Issues[0].Target)
		assert.Equal(t, "missing_image", res.Issues[1].Code)
		assert.Equal(t, "figures/missing-html.png", res.Issues[1].Target)
	})

	t.Run("MissingMaterialAndPathTraversal", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: Study\nauthors: [Ada]\nabstract: Test data\n---\n![Traversal](../secret.png)\n[Data](materials/missing.csv)\n",
		})
		res, err := ValidateManuscript(t.Context(), gitRepo, head, 1024*1024)
		require.NoError(t, err)
		assert.False(t, res.Valid)
		require.Len(t, res.Issues, 2)
		assert.Equal(t, "missing_image", res.Issues[0].Code)
		assert.Equal(t, "missing_material", res.Issues[1].Code)
	})

	t.Run("InvalidFrontmatter", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"paper.md": "---\ntitle: [\n---\nBody\n",
		})
		res, err := ValidateManuscript(t.Context(), gitRepo, head, 1024*1024)
		require.NoError(t, err)
		assert.False(t, res.Valid)
		require.Len(t, res.Issues, 1)
		assert.Equal(t, "invalid_frontmatter", res.Issues[0].Code)
	})

	t.Run("IncompleteMetadata", func(t *testing.T) {
		repo, head := commitPaperTree(t, map[string]string{"paper.md": "---\ntitle: Study\n---\nFindings"})
		res, err := ValidateManuscript(t.Context(), repo, head, 1024)
		require.NoError(t, err)
		assert.True(t, res.Valid)
		assert.Zero(t, res.EvidenceLevel)
		require.Len(t, res.Issues, 2)
		assert.Equal(t, "missing_authors", res.Issues[0].Code)
		assert.Equal(t, "missing_abstract", res.Issues[1].Code)
	})

	t.Run("MissingManuscript", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"README.md": "Code only",
		})
		res, err := ValidateManuscript(t.Context(), gitRepo, head, 1024*1024)
		require.NoError(t, err)
		assert.False(t, res.Valid)
		assert.True(t, res.Missing)
		require.Len(t, res.Issues, 1)
		assert.Equal(t, "manuscript_missing", res.Issues[0].Code)
	})
}
