// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package options

import (
	"github.com/AI4Tuffy/ourfruit/modules/assetfs"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	options_embed "github.com/AI4Tuffy/ourfruit/options"
)

func CustomAssets() *assetfs.Layer {
	return assetfs.Local("custom", setting.CustomPath, "options")
}

func BuiltinAssets() *assetfs.Layer {
	return assetfs.Embedded("builtin", options_embed.Files)
}

func AssetFS() *assetfs.LayeredFS {
	return assetfs.Layered(CustomAssets(), BuiltinAssets())
}

// Locale reads the content of a specific locale from the embedded or custom path.
func Locale(name string) ([]byte, error) {
	return AssetFS().ReadFile("locale", name)
}

// Readme reads the content of a specific readme from the embedded or custom path.
func Readme(name string) ([]byte, error) {
	return AssetFS().ReadFile("readme", name)
}

// License reads the content of a specific license from the embedded or custom path.
func License(name string) ([]byte, error) {
	return AssetFS().ReadFile("license", name)
}

// Labels reads the content of a specific labels from the embedded or custom path.
func Labels(name string) ([]byte, error) {
	return AssetFS().ReadFile("label", name)
}
