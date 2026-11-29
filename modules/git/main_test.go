// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package git

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/git/gitrepo"
	"github.com/AI4Tuffy/ourfruit/modules/test"
)

var testReposDir string

func mockRepository(repoPath string) RepositoryFacade {
	if !filepath.IsAbs(repoPath) {
		// resolve repository path relative to the unit test fixture directory
		repoPath, _ = filepath.Abs(filepath.Join(testReposDir, repoPath))
	}
	return gitrepo.RepositoryUnmanaged(repoPath)
}

func TestMain(m *testing.M) {
	var err error
	if testReposDir, err = test.GitTestReposDir(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "unable to extract git test fixtures: %v\n", err)
		os.Exit(1)
	}
	RunGitTests(m)
}
