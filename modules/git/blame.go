// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package git

import (
	"context"
	"fmt"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
)

func LineBlameCommitID(ctx context.Context, repo RepositoryFacade, revision, file string, line uint) (string, error) {
	stdout, _, err := gitcmd.NewCommand("blame").WithRepo(repo).
		AddOptionFormat("-L %d,%d", line, line).
		AddOptionValues("-p", revision).
		AddDashesAndList(file).
		RunStdString(ctx)
	if err != nil {
		return "", err
	}
	commitID, _, _ := strings.Cut(stdout, " ")
	if !IsStringValidObjectID(nil, commitID) {
		return "", fmt.Errorf("LineBlameCommitID: invalid commit ID %q", commitID)
	}
	return commitID, nil
}
