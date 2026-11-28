// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"archive/zip"
	"bytes"
	gocontext "context"
	"io"
	"net/http"
	"path"

	"github.com/AI4Tuffy/ourfruit/modules/base"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
	"github.com/AI4Tuffy/ourfruit/modules/lfs"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	repo_router "github.com/AI4Tuffy/ourfruit/routers/web/repo"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

var (
	MaxMaterialArchiveFiles       = 500
	MaxMaterialArchiveBytes int64 = 100 * 1024 * 1024
)

func materialByteSize(ctx gocontext.Context, blob *git.Blob) int64 {
	size := blob.Size(ctx)
	if !setting.LFS.StartServer || size <= 0 || size > lfs.MetaFileMaxSize {
		return size
	}
	raw, err := blob.GetBlobBytes(ctx, lfs.MetaFileMaxSize)
	if err != nil {
		return size
	}
	if pointer, _ := lfs.ReadPointerFromBuffer(raw); pointer.IsValid() {
		return pointer.Size
	}
	return size
}

func Materials(ctx *context.Context) {
	ctx.Data["PageIsPaperMaterials"] = true
	ctx.Data["Title"] = ctx.Tr("repo.paper.supplementary_materials")
	snapshot := selectedPaper(ctx)
	if snapshot == nil {
		return
	}
	files, err := paper_service.Materials(ctx, ctx.Repo.GitRepo, snapshot.Commit)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["MaterialFiles"] = files
	ctx.Data["MaterialsDir"] = paper_service.MaterialsDir
	ctx.Data["RepositoryUploadEnabled"] = setting.Repository.Upload.Enabled
	ctx.Data["DownloadMaterialsEnabled"] = !setting.Repository.DisableDownloadSourceArchives
	ctx.HTML(http.StatusOK, "paper/materials")
}

func MaterialFile(ctx *context.Context) {
	name := ctx.Repo.TreePath
	if ctx.Repo.Commit == nil || !paper_service.IsMaterialPath(name) {
		ctx.NotFound()
		return
	}
	entry, err := ctx.Repo.Commit.GetTreeEntryByPath(ctx, ctx.Repo.GitRepo, path.Join(paper_service.MaterialsDir, name))
	if err != nil {
		repo_router.HandleGitError(ctx, err)
		return
	}
	if !entry.IsRegular() && !entry.IsExecutable() {
		ctx.NotFound()
		return
	}
	if err := repo_router.ServeBlobOrLFS(ctx, entry.Blob(ctx.Repo.GitRepo), &ctx.Repo.Commit.Committer.When); err != nil {
		ctx.ServerErrorAuto(err)
	}
}

func addMaterialToArchive(ctx *context.Context, archive *zip.Writer, file *git.TreeEntry) error {
	prefix, content, err := repo_router.OpenBlobReader(ctx, ctx.Repo.Repository.ID, file.Blob(ctx.Repo.GitRepo))
	if err != nil {
		return err
	}
	defer content.Close()
	header := &zip.FileHeader{Name: file.Name(), Method: zip.Deflate, Modified: ctx.Repo.Commit.Committer.When}
	if file.IsExecutable() {
		header.SetMode(0o755)
	} else {
		header.SetMode(0o644)
	}
	dst, err := archive.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, io.MultiReader(bytes.NewReader(prefix), content))
	return err
}

func DownloadPaperMaterials(ctx *context.Context) {
	if ctx.Repo.Commit == nil || !git.IsStringValidObjectID(ctx.Repo.GetObjectFormat(), ctx.PathParam("*")) {
		ctx.NotFound()
		return
	}
	files, err := paper_service.Materials(ctx, ctx.Repo.GitRepo, ctx.Repo.Commit)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if len(files) == 0 {
		ctx.NotFound()
		return
	}
	if len(files) > MaxMaterialArchiveFiles {
		ctx.HTTPError(http.StatusRequestEntityTooLarge, ctx.Locale.TrString("repo.paper.materials_archive_too_large"))
		return
	}
	var totalBytes int64
	for _, file := range files {
		totalBytes += materialByteSize(ctx, file.Blob(ctx.Repo.GitRepo))
		if totalBytes > MaxMaterialArchiveBytes {
			ctx.HTTPError(http.StatusRequestEntityTooLarge, ctx.Locale.TrString("repo.paper.materials_archive_too_large"))
			return
		}
	}
	ctx.SetServeHeaders(httplib.ServeHeaderOptions{
		ContentType: "application/zip", ContentDisposition: httplib.ContentDispositionAttachment,
		Filename: ctx.Repo.Repository.Name + "-materials-" + base.ShortSha(ctx.Repo.Commit.ID.String()) + ".zip",
	})
	archive := zip.NewWriter(ctx.Resp)
	for _, file := range files {
		if err := addMaterialToArchive(ctx, archive, file); err != nil {
			if ctx.Written() {
				log.Error("Writing supplementary material %q: %v", file.Name(), err)
			} else {
				ctx.ServerErrorAuto(err)
			}
			return
		}
	}
	if err := archive.Close(); err != nil {
		log.Error("Finishing supplementary materials ZIP: %v", err)
	}
}
