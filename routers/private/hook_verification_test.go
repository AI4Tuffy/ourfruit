// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package private

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/git"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerifyCommits(t *testing.T) {
	unittest.PrepareTestEnv(t)

	gitRepo, err := git.OpenRepositoryLocal(t.Context(), "tests/repos/repo1_hook_verification")
	require.NoError(t, err)
	defer gitRepo.Close()

	objectFormat, err := gitRepo.GetObjectFormat(t.Context())
	assert.NoError(t, err)

	// the fixture is signed with GPG, which is no longer verified, so only unsigned and GPG-signed rejections remain testable here
	for _, tc := range []struct{ base, head string }{
		{"72920278f2f999e3005801e5d5b8ab8139d3641c", "d766f2917716d45be24bfa968b8409544941be32"}, // GPG signed
		{objectFormat.EmptyObjectID().String(), "93eac826f6188f34646cea81bf426aa5ba7d3bfe"},      // new branch, GPG signed
		{"9779d17a04f1e2640583d35703c62460b2d86e0a", "72920278f2f999e3005801e5d5b8ab8139d3641c"}, // unsigned
		{objectFormat.EmptyObjectID().String(), "9ce3f779ae33f31fce17fac3c512047b75d7498b"},      // new branch, unsigned
	} {
		assert.Error(t, verifyCommits(t.Context(), tc.base, tc.head, gitRepo, nil))
	}

	err = verifyCommits(t.Context(), objectFormat.EmptyObjectID().String(), "gitea-missing-revision", gitRepo, nil)
	assert.ErrorContains(t, err, "fatal: ambiguous argument 'gitea-missing-revision'")
}
