// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build bindata

package public

//go:generate go run ../../build/generate-bindata.go ../../public bindata.dat

import (
	"sync"

	"github.com/AI4Tuffy/ourfruit/modules/assetfs"

	_ "embed"
)

//go:embed bindata.dat
var bindata []byte

var BuiltinAssets = sync.OnceValue(func() *assetfs.Layer {
	return assetfs.Bindata("builtin(bindata)", assetfs.NewEmbeddedFS(bindata))
})
