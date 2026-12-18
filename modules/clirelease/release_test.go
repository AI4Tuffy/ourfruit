// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package clirelease

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelease(t *testing.T) {
	const base = "https://example.org/research/"
	fsys := fstest.MapFS{}
	empty, err := load(fsys, base)
	require.NoError(t, err)
	assert.Empty(t, empty.Version)
	assert.Empty(t, empty.Assets)

	const name = "ourfruit-cli-1.0+dev-linux-amd64.zip"
	const url = base + "api/v1/cli/releases/1.0+dev/assets/"
	data := []byte("archive")
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	fsys["files/VERSION"] = &fstest.MapFile{Data: []byte("1.0+dev\n")}
	fsys["files/"+Checksums] = &fstest.MapFile{Data: []byte(hash + "  " + name + "\n")}
	_, err = load(fsys, base)
	require.Error(t, err)
	fsys["files/"+name] = &fstest.MapFile{Data: data}
	release, err := load(fsys, base)
	require.NoError(t, err)
	assert.Equal(t, base+"-/cli", release.HTMLURL)
	assert.Equal(t, url+Checksums, release.ChecksumsURL)
	require.Len(t, release.Assets, 1)
	asset := release.Assets[0]
	assert.Equal(t, url+name, asset.BrowserDownloadURL)
	assert.Equal(t, "linux", asset.OS)
	assert.Equal(t, "amd64", asset.Arch)
	assert.Equal(t, int64(len(data)), asset.Size)
	assert.Equal(t, hash, asset.SHA256)
	for _, entry := range []string{"", hash + "  VERSION", strings.Repeat("x", 64) + "  " + name} {
		fsys["files/"+Checksums].Data = []byte(entry)
		_, err = load(fsys, base)
		require.Error(t, err)
	}
}
