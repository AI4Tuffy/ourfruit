// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package process

// pprof goroutine labels, following the prometheus label name rules so profiles can be gathered by external tools
const (
	LabelGracefulLifecycle  = "graceful_lifecycle"
	LabelPid                = "pid"
	LabelPpid               = "ppid"
	LabelProcessType        = "process_type"
	LabelProcessDescription = "process_description"
)
