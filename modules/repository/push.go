// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repository

import (
	"github.com/AI4Tuffy/ourfruit/modules/git"
)

// PushUpdateOptions defines the push update options
type PushUpdateOptions struct {
	PusherID     int64
	PusherName   string
	RepoUserName string
	RepoName     string

	// FIXME: this struct's design is not right, the changed commits should be in a separate slice

	RefFullName git.RefName // branch, tag or other name to push
	OldCommitID string
	NewCommitID string
}

// IsNewRef return true if it's a first-time push to a branch, tag or etc.
func (opts *PushUpdateOptions) IsNewRef() bool {
	commitID, err := git.NewIDFromString(opts.OldCommitID)
	return err == nil && commitID.IsZero()
}

// IsDelRef return true if it's a deletion to a branch or tag
func (opts *PushUpdateOptions) IsDelRef() bool {
	commitID, err := git.NewIDFromString(opts.NewCommitID)
	return err == nil && commitID.IsZero()
}

// RefName returns simple name for ref
func (opts *PushUpdateOptions) RefName() string {
	return opts.RefFullName.ShortName()
}

// RepoFullName returns repo full name
func (opts *PushUpdateOptions) RepoFullName() string {
	return opts.RepoUserName + "/" + opts.RepoName
}
