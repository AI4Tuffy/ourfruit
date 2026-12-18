// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package templates

import (
	"github.com/AI4Tuffy/ourfruit/modules/assetfs"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	templates_embed "github.com/AI4Tuffy/ourfruit/templates"
)

func AssetFS() *assetfs.LayeredFS {
	return assetfs.Layered(CustomAssets(), BuiltinAssets())
}

func BuiltinAssets() *assetfs.Layer {
	return assetfs.Embedded("builtin", templates_embed.Files)
}

func CustomAssets() *assetfs.Layer {
	return assetfs.Local("custom", setting.CustomPath, "templates")
}
