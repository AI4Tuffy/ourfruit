// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package analyze

import (
	"path"
	"strings"
)

var generatedFileNames = map[string]bool{
	"go.sum":            true,
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
	"cargo.lock":        true,
	"composer.lock":     true,
	"poetry.lock":       true,
	"uv.lock":           true,
	"gemfile.lock":      true,
}

var generatedFileSuffixes = []string{".pb.go", "_pb2.py", ".designer.cs", ".js.map", ".css.map"}

// IsGenerated reports whether filePath looks like a generated file; ".gitattributes" linguist-generated overrides it.
func IsGenerated(filePath string) bool {
	base := strings.ToLower(path.Base(filePath))
	if generatedFileNames[base] {
		return true
	}
	for _, suffix := range generatedFileSuffixes {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return false
}
