// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package structs

// NotificationCount number of unread notifications
type NotificationCount struct {
	// New is the number of unread notifications
	New int64 `json:"new"`
}

// NotifySubjectStateType represents the state of a notification subject
type NotifySubjectStateType string

const (
	// NotifySubjectStateOpen is an open subject
	NotifySubjectStateOpen NotifySubjectStateType = "open"
	// NotifySubjectStateClosed is a closed subject
	NotifySubjectStateClosed NotifySubjectStateType = "closed"
	// NotifySubjectStateMerged is a merged pull request
	NotifySubjectStateMerged NotifySubjectStateType = "merged"
)

// NotifySubjectType represent type of notification subject
type NotifySubjectType string

const (
	// NotifySubjectIssue an issue is subject of a notification
	NotifySubjectIssue NotifySubjectType = "Issue"
	// NotifySubjectPull a pull is subject of an notification
	NotifySubjectPull NotifySubjectType = "Pull"
	// NotifySubjectCommit a commit is subject of an notification
	NotifySubjectCommit NotifySubjectType = "Commit"
	// NotifySubjectRepository a repository is subject of an notification
	NotifySubjectRepository NotifySubjectType = "Repository"
)
