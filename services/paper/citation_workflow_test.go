// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"testing"

	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveCitationFallback(t *testing.T) {
	gitRepo, head := commitPaperTree(t, map[string]string{
		"paper.md": "---\ntitle: Neural Graph Scaling\nauthors:\n  - Ada Lovelace\n  - Alan Turing\nabstract: Summary.\n---\nBody\n",
	})
	repo := &repo_model.Repository{Name: "neural-graph"}

	cite, err := ResolveCitation(t.Context(), gitRepo, repo, head, "v2", "https://ourfruit.example/lab/neural-graph?revision=5")
	require.NoError(t, err)
	assert.Equal(t, ManuscriptPath, cite.FileName)
	assert.Contains(t, cite.APA, "Ada Lovelace, Alan Turing")
	assert.Contains(t, cite.APA, "Neural Graph Scaling")
	assert.Contains(t, cite.APA, "[v2]")
	assert.Contains(t, cite.APA, "https://ourfruit.example/lab/neural-graph?revision=5")
	assert.Contains(t, cite.BibTeX, "@misc{")
	assert.Contains(t, cite.BibTeX, "author = {Ada Lovelace and Alan Turing}")
	assert.Contains(t, cite.BibTeX, "version = {v2}")
}

func TestResolveCitationFromCFFAndBib(t *testing.T) {
	t.Run("CFF", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"CITATION.cff": "cff-version: 1.2.0\ntitle: Atlas Study\nauthors:\n  - family-names: Chen\n    given-names: Bob\ndate-released: 2026-01-15\n",
			"paper.md":     "---\ntitle: Ignored\n---\nBody\n",
		})
		cite, err := ResolveCitation(t.Context(), gitRepo, &repo_model.Repository{Name: "atlas"}, head, "", "")
		require.NoError(t, err)
		assert.Equal(t, "CITATION.cff", cite.FileName)
		assert.Contains(t, cite.APA, "Atlas Study")
		assert.Contains(t, cite.BibTeX, "Atlas Study")
	})

	t.Run("Bib", func(t *testing.T) {
		gitRepo, head := commitPaperTree(t, map[string]string{
			"CITATION.bib": "@article{atlas2026, title={Bib Atlas}, author={Lin Xia}}",
		})
		cite, err := ResolveCitation(t.Context(), gitRepo, &repo_model.Repository{Name: "atlas"}, head, "", "")
		require.NoError(t, err)
		assert.Equal(t, "CITATION.bib", cite.FileName)
		assert.Contains(t, cite.BibTeX, "@article{atlas2026")
	})
}

func TestRenderPDFWorkflow(t *testing.T) {
	for _, engine := range []string{"", "typst", "pandoc", "weasyprint"} {
		yml, err := RenderPDFWorkflow(engine, "main")
		require.NoError(t, err)
		assert.Contains(t, yml, "branches: [main]")
		assert.Contains(t, yml, "name: "+PDFArtifactName)
		assert.Contains(t, yml, "path: paper.pdf")
	}

	_, err := RenderPDFWorkflow("unknown", "main")
	assert.Error(t, err)
}
