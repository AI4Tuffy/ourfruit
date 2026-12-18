// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/base"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/httplib"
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

type materialFile struct {
	Path, Dir, Base string
	Size            int64
}

type materialGroup struct {
	Kind, Icon string
	names      []string // file names or extensions
	Files      []materialFile
}

// groupMaterials sorts files into the sections readers look for, the last one takes unknown types
func groupMaterials(files []materialFile) []materialGroup {
	groups := []materialGroup{
		{Kind: "data", Icon: "octicon-table", names: strings.Fields(".csv .tsv .json .jsonl .ndjson .xml .xls .xlsx .ods .parquet .feather .arrow .h5 .hdf5 .nc .npy .npz .mat .rds .rdata .sav .dta .db .sqlite .fasta .fastq")},
		{Kind: "code", Icon: "octicon-file-code", names: strings.Fields(".py .ipynb .r .rmd .qmd .jl .m .sh .sql .do .sas .stan .c .cpp .h .go .rs .java .js .ts .yaml .yml .toml .ini .cfg makefile dockerfile snakefile requirements.txt")},
		{Kind: "figures", Icon: "octicon-image", names: strings.Fields(".png .jpg .jpeg .svg .gif .webp .tif .tiff .eps")},
		{Kind: "documents", Icon: "octicon-file", names: strings.Fields(".pdf .md .txt .tex .doc .docx .odt .rtf .html")},
		{Kind: "other", Icon: "octicon-package"},
	}
	for _, file := range files {
		name := strings.ToLower(file.Base)
		if ext := path.Ext(name); slices.Contains([]string{".gz", ".bz2", ".xz", ".zst"}, ext) {
			name = strings.TrimSuffix(name, ext)
		}
		i := slices.IndexFunc(groups, func(group materialGroup) bool {
			return slices.Contains(group.names, name) || slices.Contains(group.names, path.Ext(name))
		})
		if i < 0 {
			i = len(groups) - 1
		}
		groups[i].Files = append(groups[i].Files, file)
	}
	return slices.DeleteFunc(groups, func(group materialGroup) bool { return len(group.Files) == 0 })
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
	items := make([]materialFile, len(files))
	var totalBytes int64
	for i, file := range files {
		dir, base := path.Split(file.Name())
		items[i] = materialFile{Path: file.Name(), Dir: dir, Base: base, Size: file.GetSize(ctx, ctx.Repo.GitRepo)}
		totalBytes += items[i].Size
	}
	ctx.Data["MaterialGroups"] = groupMaterials(items)
	ctx.Data["MaterialCount"] = len(files)
	ctx.Data["MaterialBytes"] = totalBytes
	ctx.Data["PaperPageLink"] = ctx.Repo.RepoLink + "/materials"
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
	if err := repo_router.ServeBlob(ctx, entry.Blob(ctx.Repo.GitRepo), &ctx.Repo.Commit.Committer.When); err != nil {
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
		totalBytes += file.Blob(ctx.Repo.GitRepo).Size(ctx)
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
