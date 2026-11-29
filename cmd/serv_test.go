// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package cmd

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/perm"
	"github.com/AI4Tuffy/ourfruit/modules/git"

	"github.com/stretchr/testify/assert"
)

func TestGetAccessMode(t *testing.T) {
	cases := []struct {
		verb     string
		expected perm.AccessMode
	}{
		{git.CmdVerbUploadPack, perm.AccessModeRead},
		{git.CmdVerbUploadArchive, perm.AccessModeRead},
		{git.CmdVerbReceivePack, perm.AccessModeWrite},
	}
	for _, tc := range cases {
		t.Run(tc.verb, func(t *testing.T) {
			mode, ok := getAccessMode(tc.verb)
			assert.True(t, ok)
			assert.Equal(t, tc.expected, mode)
		})
	}
}

// TestGetAccessModeUnknownVerb locks in the invariant that getAccessMode reports
// ok=false for unrecognised verbs, so runServ rejects them. An unknown verb has
// no valid access mode; if it were treated as AccessModeNone (0) it would pass
// the `userMode < mode` permission check in routers/private/serv.go.
func TestGetAccessModeUnknownVerb(t *testing.T) {
	cases := []string{
		"git-lfs-authenticate",
		"git-lfs-transfer",
		"git-unknown-verb",
	}
	for _, verb := range cases {
		t.Run(verb, func(t *testing.T) {
			mode, ok := getAccessMode(verb)
			assert.False(t, ok)
			assert.Equal(t, perm.AccessModeNone, mode)
		})
	}
}
