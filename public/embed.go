// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package public

import "embed"

// "all:" keeps Vite's ".vite" manifest and "_"-prefixed chunks
//
//go:embed all:assets all:.well-known
var Files embed.FS
