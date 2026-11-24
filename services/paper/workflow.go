// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"fmt"
	"strings"
)

// RenderPDFWorkflow returns an Actions workflow YAML that compiles paper.md into the paper-pdf artifact.
func RenderPDFWorkflow(engine, defaultBranch string) (string, error) {
	branch := strings.TrimSpace(defaultBranch)
	if branch == "" {
		branch = "main"
	}

	normalized := strings.ToLower(strings.TrimSpace(engine))
	if normalized == "" {
		normalized = "typst"
	}

	var buildSteps string
	switch normalized {
	case "typst":
		buildSteps = `      - name: Compile manuscript with Pandoc + Typst
        run: |
          if [ -f paper.typ ]; then
            typst compile paper.typ paper.pdf
          else
            pandoc paper.md -o paper.pdf --pdf-engine=typst
          fi`
	case "pandoc":
		buildSteps = `      - name: Compile manuscript with Pandoc
        run: pandoc paper.md -o paper.pdf`
	case "weasyprint":
		buildSteps = `      - name: Compile manuscript with Pandoc + WeasyPrint
        run: pandoc paper.md -o paper.pdf --pdf-engine=weasyprint`
	default:
		return "", fmt.Errorf("RenderPDFWorkflow: unsupported engine %q (expected typst, pandoc, or weasyprint)", engine)
	}

	return fmt.Sprintf(`name: Build Paper PDF

on:
  push:
    branches: [%s]
  pull_request:

jobs:
  pdf:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
%s
      - name: Upload paper.pdf artifact
        if: always() && hashFiles('paper.pdf') != ''
        uses: actions/upload-artifact@v4
        with:
          name: %s
          path: paper.pdf
`, branch, buildSteps, PDFArtifactName), nil
}
