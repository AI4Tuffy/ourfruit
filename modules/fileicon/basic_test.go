// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package fileicon_test

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/fileicon"
	"github.com/AI4Tuffy/ourfruit/modules/git"

	"github.com/stretchr/testify/assert"
)

func TestEntryIconName(t *testing.T) {
	for _, testCase := range []struct {
		expected string
		entry    fileicon.EntryInfo
	}{
		{"octicon-file", fileicon.EntryInfo{BaseName: "test.js", EntryMode: git.EntryModeBlob}},
		{"octicon-file-directory-fill", fileicon.EntryInfo{BaseName: "dir", EntryMode: git.EntryModeTree}},
		{"octicon-file-directory-open-fill", fileicon.EntryInfo{BaseName: "dir", EntryMode: git.EntryModeTree, IsOpen: true}},
		{"octicon-file-symlink-file", fileicon.EntryInfo{BaseName: "link", EntryMode: git.EntryModeSymlink}},
		{"octicon-file-directory-symlink", fileicon.EntryInfo{BaseName: "link", EntryMode: git.EntryModeSymlink, SymlinkToMode: git.EntryModeTree}},
		{"octicon-file-submodule", fileicon.EntryInfo{BaseName: "sub", EntryMode: git.EntryModeCommit}},
	} {
		assert.Equal(t, testCase.expected, fileicon.EntryIconName(&testCase.entry))
	}
}
