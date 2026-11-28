// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package fileicon

import (
	"html/template"

	"github.com/AI4Tuffy/ourfruit/modules/svg"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

func EntryIconName(entry *EntryInfo) string {
	svgName := "octicon-file"
	switch {
	case entry.EntryMode.IsLink():
		svgName = "octicon-file-symlink-file"
		if entry.SymlinkToMode.IsDir() {
			svgName = "octicon-file-directory-symlink"
		}
	case entry.EntryMode.IsDir():
		svgName = util.Iif(entry.IsOpen, "octicon-file-directory-open-fill", "octicon-file-directory-fill")
	case entry.EntryMode.IsSubModule():
		svgName = "octicon-file-submodule"
	}
	return svgName
}

func RenderEntryIconHTML(entry *EntryInfo) template.HTML {
	return svg.RenderHTML(EntryIconName(entry))
}
