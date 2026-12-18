// Copyright 2025 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"net/http"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
	files_service "github.com/AI4Tuffy/ourfruit/services/repository/files"
)

func DiffPreviewPost(ctx *context.Context) {
	newContent := ctx.FormString("content")
	treePath := files_service.CleanGitTreePath(ctx.Repo.TreePath)
	if treePath == "" {
		ctx.HTTPError(http.StatusBadRequest, "file name to diff is invalid")
		return
	}

	structured := treePath == paper.ManuscriptPath && ctx.Req.PostForm.Has("paper_fields")
	entry, err := ctx.Repo.Commit.GetTreeEntryByPath(ctx, ctx.Repo.GitRepo, treePath)
	if structured && ctx.FormBool("paper_preview") && errors.Is(err, util.ErrNotExist) {
		content, err := submittedManuscript(ctx, "", newContent)
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		previewManuscript(ctx, content)
		return
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	} else if entry.IsDir() {
		ctx.HTTPError(http.StatusUnprocessableEntity)
		return
	}

	oldContent, err := entry.Blob(ctx.Repo.GitRepo).GetBlobContent(ctx, setting.UI.MaxDisplayFileSize)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	getDiff := files_service.GetDiffPreview
	if structured {
		draft, err := splitDraft(ctx)
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		if draft.Metadata.MultiFile {
			getDiff = files_service.GetCombinedDiffPreview
			meta, body, editErr := editSplitDraft(ctx, draft, newContent)
			if editErr != nil {
				ctx.JSONErrorAuto(editErr)
				return
			}
			oldContent, err = repo_service.InitialManuscript(draft.Metadata, string(draft.Body))
			if err == nil {
				newContent, err = repo_service.InitialManuscript(meta, body)
			}
		} else {
			newContent, err = submittedManuscript(ctx, oldContent, newContent)
		}
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		if ctx.FormBool("paper_preview") {
			previewManuscript(ctx, newContent)
			return
		}
	}
	diff, err := getDiff(ctx, ctx.Repo.Repository, ctx.Repo.BranchName, treePath, oldContent, newContent)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if len(diff.Files) != 0 {
		file := diff.Files[0]
		ctx.Data["File"] = file
		parts := groupPaperChanges(file)
		if strings.HasSuffix(treePath, ".md") && int64(len(newContent)) < setting.UI.MaxDisplayFileSize {
			before := newPaperExcerpt(ctx, oldContent, treePath, ctx.Repo.Commit.ID.String())
			after := newPaperExcerpt(ctx, newContent, treePath, "")
			if err := renderPaperChanges(parts, before, after); err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
		ctx.Data["Changes"] = parts
	}

	ctx.HTML(http.StatusOK, tplEditDiffPreview)
}
