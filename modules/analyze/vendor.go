// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package analyze

import (
	"path"
	"strings"
)

var vendorDirs = map[string]bool{
	"vendor":           true,
	"vendors":          true,
	"node_modules":     true,
	"bower_components": true,
	"third_party":      true,
	"thirdparty":       true,
	"3rdparty":         true,
	"external":         true,
	"deps":             true,
	"dependencies":     true,
	"dist":             true,
	"cache":            true,
	".vscode":          true,
	".idea":            true,
}

// IsVendor reports whether treePath looks like third-party or tooling content; ".gitattributes" linguist-vendored overrides it.
func IsVendor(treePath string) bool {
	dirs, base := path.Split(treePath)
	for dir := range strings.SplitSeq(strings.ToLower(dirs), "/") {
		if vendorDirs[dir] {
			return true
		}
	}
	lowerBase := strings.ToLower(base)
	switch lowerBase {
	case "configure", "config.guess", "config.sub", "gradlew", "gradlew.bat", "mvnw", "mvnw.cmd":
		return true
	}
	return strings.HasSuffix(lowerBase, ".min.js") || strings.HasSuffix(lowerBase, ".min.css")
}
