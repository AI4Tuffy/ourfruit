// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGroupMaterials(t *testing.T) {
	var files []materialFile
	for _, name := range []string{"requirements.txt", "counts.CSV", "raw.csv.gz", "notes.txt", "bundle.zip", "LICENSE"} {
		files = append(files, materialFile{Base: name})
	}
	got := map[string][]string{}
	for _, group := range groupMaterials(files) {
		for _, file := range group.Files {
			got[group.Kind] = append(got[group.Kind], file.Base)
		}
	}
	assert.Equal(t, map[string][]string{
		"data":      {"counts.CSV", "raw.csv.gz"},
		"code":      {"requirements.txt"},
		"documents": {"notes.txt"},
		"other":     {"bundle.zip", "LICENSE"},
	}, got)
}
