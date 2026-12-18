// Copyright 2025 Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	context_service "github.com/AI4Tuffy/ourfruit/services/context"
	files_service "github.com/AI4Tuffy/ourfruit/services/repository/files"
)

func editorHandleFileOperationError(ctx *context_service.Context, err error) {
	if htmlMsg, ok := util.ErrorTranslateHTML(err, ctx.Locale); ok {
		ctx.JSONError(htmlMsg)
	} else if errAs, ok := errors.AsType[git.ErrNotExist](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.file_modifying_no_longer_exists", errAs.RelPath))
	} else if errAs, ok := errors.AsType[files_service.ErrFilenameInvalid](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.filename_is_invalid", errAs.Path))
	} else if errAs, ok := errors.AsType[files_service.ErrFilePathInvalid](err); ok {
		switch errAs.Type {
		case git.EntryModeSymlink:
			ctx.JSONError(ctx.Tr("repo.editor.file_is_a_symlink", errAs.Path))
		case git.EntryModeTree:
			ctx.JSONError(ctx.Tr("repo.editor.filename_is_a_directory", errAs.Path))
		case git.EntryModeBlob:
			ctx.JSONError(ctx.Tr("repo.editor.directory_is_a_file", errAs.Path))
		default:
			ctx.JSONError(ctx.Tr("repo.editor.filename_is_invalid", errAs.Path))
		}
	} else if errAs, ok := errors.AsType[files_service.ErrRepoFileAlreadyExists](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.file_already_exists", errAs.Path))
	} else if _, ok := errors.AsType[git_model.ErrBranchAlreadyExists](err); ok {
		ctx.JSONError(ctx.Tr("repo.paper.copy_failed"))
	} else if _, ok := errors.AsType[git.ErrBranchNotExist](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.draft_unavailable"))
	} else if _, ok := errors.AsType[git_model.ErrBranchNotExist](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.draft_unavailable"))
	} else if _, ok := errors.AsType[files_service.ErrCommitIDDoesNotMatch](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.draft_changed"))
	} else if _, ok := errors.AsType[*git.ErrPushOutOfDate](err); ok {
		ctx.JSONError(ctx.Tr("repo.editor.draft_changed"))
	} else if errors.Is(err, util.ErrPermissionDenied) {
		ctx.JSONError(ctx.Tr("repo.editor.save_denied"))
	} else if errors.Is(err, util.ErrNotExist) {
		ctx.JSONError(ctx.Tr("error.not_found"))
	} else {
		log.Error("Editor save failed for %s: %v", ctx.Repo.RepoLink, err)
		ctx.JSONError(ctx.Tr("repo.editor.save_failed"))
	}
}
