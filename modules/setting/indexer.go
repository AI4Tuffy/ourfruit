// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

import (
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/log"
)

// Indexer settings, issues are always indexed by the database
var Indexer = struct {
	StartupTimeout time.Duration
}{}

func loadIndexerFrom(rootCfg ConfigProvider) {
	sec := rootCfg.Section("indexer")
	if typ := sec.Key("ISSUE_INDEXER_TYPE").String(); typ != "" && typ != "db" {
		LogStartupProblem(1, log.WARN, "[indexer] ISSUE_INDEXER_TYPE %q is no longer supported, issues are searched in the database", typ)
	}
	if sec.Key("REPO_INDEXER_ENABLED").MustBool(false) {
		LogStartupProblem(1, log.WARN, "[indexer] REPO_INDEXER_ENABLED is no longer supported, code search has been removed")
	}
	Indexer.StartupTimeout = sec.Key("STARTUP_TIMEOUT").MustDuration(30 * time.Second)
}
