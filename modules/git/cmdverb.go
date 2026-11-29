// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package git

const (
	CmdVerbUploadPack    = "git-upload-pack"
	CmdVerbUploadArchive = "git-upload-archive"
	CmdVerbReceivePack   = "git-receive-pack"
)

func IsAllowedVerbForServe(verb string) bool {
	switch verb {
	case CmdVerbUploadPack,
		CmdVerbUploadArchive,
		CmdVerbReceivePack:
		return true
	}
	return false
}
