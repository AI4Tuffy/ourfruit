// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"

	"github.com/AI4Tuffy/ourfruit/cmd/paper/cli"
)

var Version = "development"

func main() {
	os.Exit(papercli.Run(papercli.NewApp(Version)))
}
