// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package indexer

import (
	"sync"

	code_indexer "github.com/AI4Tuffy/ourfruit/modules/indexer/code"
	issue_indexer "github.com/AI4Tuffy/ourfruit/modules/indexer/issues"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"
)

var startup sync.WaitGroup

// Init initialize the repo indexer
func Init() error {
	notify_service.RegisterNotifier(NewNotifier())

	issue_indexer.InitIssueIndexer(&startup)
	code_indexer.Init(&startup)
	return nil
}

func WaitForStartup() {
	startup.Wait()
}
