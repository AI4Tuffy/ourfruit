// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package clirelease

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"
)

//go:embed all:files
var files embed.FS

const Checksums = "SHA256SUMS"

func Latest(appURL string) (*api.CLIRelease, error) {
	return load(files, appURL)
}

func load(fsys fs.FS, appURL string) (*api.CLIRelease, error) {
	data, err := fs.ReadFile(fsys, "files/VERSION")
	if errors.Is(err, fs.ErrNotExist) {
		return &api.CLIRelease{}, nil // development build without packaged clients
	}
	if err != nil {
		return nil, err
	}
	version := strings.TrimSpace(string(data))
	if version == "" || version == "latest" {
		return nil, errors.New("invalid CLI version")
	}
	base := appURL + "api/v1/cli/releases/" + version + "/assets/"
	release := &api.CLIRelease{Version: version, HTMLURL: appURL + "-/cli", ChecksumsURL: base + Checksums}
	sums, err := fs.ReadFile(fsys, "files/"+Checksums)
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(sums)) {
		hash, name, _ := strings.Cut(strings.TrimSpace(line), "  ")
		platform, prefix := strings.CutPrefix(name, "ourfruit-cli-"+version+"-")
		target, suffix := strings.CutSuffix(platform, ".zip")
		osName, arch, ok := strings.Cut(target, "-")
		digest, err := hex.DecodeString(hash)
		if !prefix || !suffix || !ok || strings.Contains(name, "/") || err != nil || len(digest) != sha256.Size {
			return nil, fmt.Errorf("invalid CLI checksum entry %q", name)
		}
		info, err := fs.Stat(fsys, "files/"+name)
		if err != nil {
			return nil, err
		}
		release.Assets = append(release.Assets, api.CLIAsset{
			Name: name, OS: osName, Arch: arch, Size: info.Size(), SHA256: hash, BrowserDownloadURL: base + name,
		})
	}
	if len(release.Assets) == 0 {
		return nil, errors.New("empty CLI release")
	}
	return release, nil
}

func Open(release *api.CLIRelease, name string) (io.ReadSeekCloser, error) {
	if name != Checksums && !slices.ContainsFunc(release.Assets, func(asset api.CLIAsset) bool { return name == asset.Name }) {
		return nil, fs.ErrNotExist
	}
	file, err := files.Open("files/" + name)
	if err != nil {
		return nil, err
	}
	reader, ok := file.(io.ReadSeekCloser)
	if !ok {
		_ = file.Close()
		return nil, fs.ErrInvalid
	}
	return reader, nil
}
