// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"time"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/httpcache"
	"github.com/AI4Tuffy/ourfruit/routers/common"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

func checkDownloadTokenScope(ctx *context.Context) bool {
	context.CheckRepoScopedToken(ctx, auth_model.Read)
	return !ctx.Written()
}

// ServeBlob downloads a git.Blob with ETag caching.
func ServeBlob(ctx *context.Context, blob *git.Blob, lastModified *time.Time) error {
	if httpcache.HandleGenericETagPrivateCache(ctx.Req, ctx.Resp, `"`+blob.ID.String()+`"`, lastModified) {
		return nil
	}
	return common.ServeBlob(ctx.Base, ctx.Repo.Repository, ctx.Repo.TreePath, blob, lastModified)
}

func getBlobForEntry(ctx *context.Context) (*git.Blob, *time.Time) {
	entry, err := ctx.Repo.Commit.GetTreeEntryByPath(ctx, ctx.Repo.GitRepo, ctx.Repo.TreePath)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return nil, nil
	}

	if entry.IsDir() || entry.IsSubModule() {
		ctx.NotFound()
		return nil, nil
	}

	latestCommit, err := ctx.Repo.GitRepo.GetTreePathLatestCommit(ctx, ctx.Repo.Commit.ID.String(), ctx.Repo.TreePath)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return nil, nil
	}
	lastModified := &latestCommit.Committer.When

	return entry.Blob(ctx.Repo.GitRepo), lastModified
}

// SingleDownload download a file by repos path
func SingleDownload(ctx *context.Context) {
	if !checkDownloadTokenScope(ctx) {
		return
	}

	blob, lastModified := getBlobForEntry(ctx)
	if blob == nil {
		return
	}

	if err := common.ServeBlob(ctx.Base, ctx.Repo.Repository, ctx.Repo.TreePath, blob, lastModified); err != nil {
		ctx.ServerErrorAuto(err)
	}
}

// DownloadByID download a file by sha1 ID
func DownloadByID(ctx *context.Context) {
	if !checkDownloadTokenScope(ctx) {
		return
	}

	blob, err := ctx.Repo.GitRepo.GetBlob(ctx.PathParam("sha"))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if err = common.ServeBlob(ctx.Base, ctx.Repo.Repository, ctx.Repo.TreePath, blob, nil); err != nil {
		ctx.ServerErrorAuto(err)
	}
}
