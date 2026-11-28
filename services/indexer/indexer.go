// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package indexer

import (
	"sync"

	issue_indexer "github.com/AI4Tuffy/ourfruit/modules/indexer/issues"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"
)

var startup sync.WaitGroup

// Init initializes the issue indexer
func Init() error {
	notify_service.RegisterNotifier(NewNotifier())

	issue_indexer.InitIssueIndexer(&startup)
	return nil
}

func WaitForStartup() {
	startup.Wait()
}
