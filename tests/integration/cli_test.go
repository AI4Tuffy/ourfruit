// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCLIDownloads(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	const releases = "/api/v1/cli/releases/"
	info := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", "/api/v1/cli"), http.StatusOK), &api.CLIInfo{})
	assert.Equal(t, "ourfruit CLI", info.Name)
	assert.Equal(t, "ourfruit", info.Command)
	assert.Equal(t, "v1", info.APIVersion)
	assert.Equal(t, setting.AppURL+"-/cli", info.HTMLURL)
	assert.Equal(t, setting.AppURL+"-/docs/paper-cli", info.DocumentationURL)
	page := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/-/cli"), http.StatusOK).Body)
	assert.Equal(t, info.Name, page.doc.Find("#cli-title").Text())
	guide := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/-/docs/paper-cli"), http.StatusOK).Body)
	AssertHTMLElement(t, guide, `main a[href="/-/cli"]`, true)
	MakeRequest(t, NewRequest(t, "GET", releases+"missing-version"), http.StatusNotFound)
	MakeRequest(t, NewRequest(t, "GET", releases+"latest/assets/VERSION"), http.StatusNotFound)
	if info.LatestReleaseURL == "" {
		MakeRequest(t, NewRequest(t, "GET", releases+"latest"), http.StatusNotFound)
		MakeRequest(t, NewRequest(t, "GET", "/-/cli/install.sh"), http.StatusNotFound)
		MakeRequest(t, NewRequest(t, "GET", "/-/cli/install.ps1"), http.StatusNotFound)
		AssertHTMLElement(t, page, ".cli-asset", false)
		return
	}
	assert.Equal(t, setting.AppURL+"api/v1/cli/releases/latest", info.LatestReleaseURL)
	release := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", releases+"latest"), http.StatusOK), &api.CLIRelease{})
	require.NotEmpty(t, release.Version)
	require.Len(t, release.Assets, 6)
	assert.Equal(t, info.HTMLURL, release.HTMLURL)
	pinned := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", releases+release.Version), http.StatusOK), &api.CLIRelease{})
	assert.Equal(t, release, pinned)
	base := releases + release.Version + "/assets/"
	assert.Equal(t, setting.AppURL+base[1:]+"SHA256SUMS", release.ChecksumsURL)
	checksums := MakeRequest(t, NewRequest(t, "GET", base+"SHA256SUMS"), http.StatusOK)
	for _, ext := range []string{"sh", "ps1"} {
		script := MakeRequest(t, NewRequest(t, "GET", "/-/cli/install."+ext), http.StatusOK)
		assert.Contains(t, script.Header().Get("Content-Type"), "text/plain")
		assert.Equal(t, "no-store", script.Header().Get("Cache-Control"))
		for _, asset := range release.Assets {
			if (asset.OS == "windows") == (ext == "ps1") {
				assert.Contains(t, script.Body.String(), asset.BrowserDownloadURL)
				assert.Contains(t, script.Body.String(), asset.SHA256)
			} else {
				assert.NotContains(t, script.Body.String(), asset.BrowserDownloadURL)
			}
		}
	}
	var targets []string
	for _, asset := range release.Assets {
		targets = append(targets, asset.OS+"-"+asset.Arch)
		assert.Equal(t, setting.AppURL+base[1:]+asset.Name, asset.BrowserDownloadURL)
		AssertHTMLElement(t, page, fmt.Sprintf(`.cli-asset a[download][href="%s"]`, asset.BrowserDownloadURL), true)
		zip := MakeRequest(t, NewRequest(t, "GET", base+asset.Name), http.StatusOK)
		assert.Equal(t, "application/zip", zip.Header().Get("Content-Type"))
		assert.Contains(t, zip.Header().Get("Content-Disposition"), asset.Name)
		assert.Equal(t, asset.Size, int64(zip.Body.Len()))
		assert.Equal(t, asset.SHA256, fmt.Sprintf("%x", sha256.Sum256(zip.Body.Bytes())))
		assert.Contains(t, checksums.Body.String(), asset.SHA256+"  "+asset.Name+"\n")
	}
	assert.ElementsMatch(t, []string{"darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64"}, targets)
	asset := release.Assets[0]
	head := MakeRequest(t, NewRequest(t, "HEAD", base+asset.Name), http.StatusOK)
	assert.Equal(t, strconv.FormatInt(asset.Size, 10), head.Header().Get("Content-Length"))
	assert.Empty(t, head.Body.Bytes())
	part := MakeRequest(t, NewRequest(t, "GET", base+asset.Name).SetHeader("Range", "bytes=0-3"), http.StatusPartialContent)
	assert.Equal(t, "PK\x03\x04", part.Body.String())
}
