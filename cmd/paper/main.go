// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"

	"github.com/AI4Tuffy/ourfruit/cmd/paper/cli"
)

func main() {
	os.Exit(papercli.Run(papercli.NewCommand()))
}
