// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"context"
	"net/url"
	"testing"

	"github.com/AI4Tuffy/ourfruit/models/perm"
	"github.com/AI4Tuffy/ourfruit/modules/private"

	"github.com/stretchr/testify/assert"
)

func TestAPIPrivateNoServ(t *testing.T) {
	onGiteaRun(t, func(*testing.T, *url.URL) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		key, user, err := private.ServNoCommand(ctx, 1)
		assert.NoError(t, err)
		assert.Equal(t, int64(2), user.ID)
		assert.Equal(t, "user2", user.Name)
		assert.Equal(t, int64(1), key.ID)
		assert.Equal(t, "user2@localhost", key.Name)
	})
}

func TestAPIPrivateServ(t *testing.T) {
	onGiteaRun(t, func(*testing.T, *url.URL) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		for _, testCase := range []struct {
			ownerName, repoName string
			mode                perm.AccessMode
			repoID              int64
		}{
			// Can push to a repo we own
			{"user2", "repo1", perm.AccessModeWrite, 1},
			// Cannot push to a private repo we're not associated with
			{"user15", "big_test_private_1", perm.AccessModeWrite, 0},
			// Cannot pull from a private repo we're not associated with
			{"user15", "big_test_private_1", perm.AccessModeRead, 0},
			// Can pull from a public repo we're not associated with
			{"user15", "big_test_public_1", perm.AccessModeRead, 17},
			// Cannot push to a public repo we're not associated with
			{"user15", "big_test_public_1", perm.AccessModeWrite, 0},
		} {
			results, extra := private.ServCommand(ctx, 1, testCase.ownerName, testCase.repoName, testCase.mode, "git-upload-pack", "")
			if testCase.repoID == 0 {
				assert.Error(t, extra.Error)
				assert.Empty(t, results)
			} else {
				assert.NoError(t, extra.Error)
				assert.Empty(t, results.UserExtDoerData)
				assert.Equal(t, int64(1), results.PublicKeyID)
				assert.Equal(t, "user2", results.UserName)
				assert.Equal(t, int64(2), results.UserID)
				assert.Equal(t, testCase.ownerName, results.OwnerName)
				assert.Equal(t, testCase.repoName, results.RepoName)
				assert.Equal(t, testCase.repoID, results.RepoID)
			}
		}
	})
}
