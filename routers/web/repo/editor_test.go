// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"net/http"
	"testing"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/services/contexttest"
	files_service "github.com/AI4Tuffy/ourfruit/services/repository/files"

	"github.com/stretchr/testify/assert"
)

func TestEditorUtils(t *testing.T) {
	unittest.PrepareTestEnv(t)
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	t.Run("getUniquePatchBranchName", func(t *testing.T) {
		branchName := getUniquePatchBranchName(t.Context(), "user2", repo)
		assert.Equal(t, "user2-patch-1", branchName)
	})
	t.Run("getClosestParentWithFiles", func(t *testing.T) {
		gitRepo, _ := git.OpenRepository(t.Context(), repo)
		defer gitRepo.Close()
		treePath := getClosestParentWithFiles(t.Context(), gitRepo, "sub-home-md-img-check", "docs/foo/bar")
		assert.Equal(t, "docs", treePath)
		treePath = getClosestParentWithFiles(t.Context(), gitRepo, "sub-home-md-img-check", "any/other")
		assert.Empty(t, treePath)
	})
}

func TestEditorSaveErrors(t *testing.T) {
	for _, tc := range []struct {
		err error
		key string
	}{
		{git.ErrBranchNotExist{Name: "private-name"}, "repo.editor.draft_unavailable"},
		{git_model.ErrBranchNotExist{BranchName: "private-name"}, "repo.editor.draft_unavailable"},
		{git_model.ErrBranchAlreadyExists{BranchName: "private-name"}, "repo.paper.copy_failed"},
		{files_service.ErrCommitIDDoesNotMatch{GivenCommitID: "private-id"}, "repo.editor.draft_changed"},
		{&git.ErrPushOutOfDate{StdErr: "private-details"}, "repo.editor.draft_changed"},
		{&git.ErrPushRejected{Message: "private-message", StdErr: "private-details"}, "repo.editor.save_failed"},
		{errors.New("private-details"), "repo.editor.save_failed"},
		{files_service.ErrUserCannotCommit{}, "repo.editor.save_denied"},
	} {
		ctx, resp := contexttest.MockContext(t, "/")
		editorHandleFileOperationError(ctx, tc.err)
		assert.Equal(t, http.StatusBadRequest, resp.Code)
		assert.Equal(t, tc.key, test.ParseJSONError(resp.Body.Bytes()).ErrorMessage)
		assert.NotContains(t, resp.Body.String(), "private-")
	}
}
