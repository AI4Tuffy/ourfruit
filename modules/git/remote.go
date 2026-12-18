// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package git

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
)

// GetRemoteAddress returns remote url of git repository in the repoPath with special remote name
func GetRemoteAddress(ctx context.Context, repo RepositoryFacade, remoteName string) (string, error) {
	cmd := gitcmd.NewCommand("remote", "get-url").AddDynamicArguments(remoteName)
	result, _, err := cmd.WithRepo(repo).RunStdString(ctx)
	if err != nil {
		return "", err
	}

	if len(result) > 0 {
		result = result[:len(result)-1]
	}
	return result, nil
}

// IsRemoteNotExistError checks whether a "git remote" subcommand failed because the remote does not exist
func IsRemoteNotExistError(err error) bool {
	return gitcmd.IsErrorExitCode(err, 2)
}
