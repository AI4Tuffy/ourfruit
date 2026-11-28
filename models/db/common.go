// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package db

import (
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

// BuildCaseInsensitiveLike returns a case-insensitive LIKE condition for the given key and value.
// Cast the search value and the database column value to the same case for case-insensitive matching.
// * SQLite: only cast ASCII chars because it doesn't handle complete Unicode case folding
// * Other databases: use database's string function, assuming that they are able to handle complete Unicode case folding correctly
func BuildCaseInsensitiveLike(key, value string) builder.Cond {
	// ToLowerASCII is about 7% faster than ToUpperASCII (according to Golang's benchmark)
	if setting.Database.Type.IsSQLite3() {
		return builder.Like{"LOWER(" + key + ")", util.ToLowerASCII(value)}
	}
	return builder.Like{"LOWER(" + key + ")", strings.ToLower(value)}
}
