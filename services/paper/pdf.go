// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	actions_model "github.com/AI4Tuffy/ourfruit/models/actions"
	"github.com/AI4Tuffy/ourfruit/models/db"
	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/lfs"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/storage"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

const (
	ManuscriptPDFPath       = "paper.pdf"
	PDFArtifactName         = "paper-pdf"
	MaxPDFBytes       int64 = 100 * 1024 * 1024
)

type PDFSource struct {
	Kind         string `json:"kind"`
	CommitSHA    string `json:"commit"`
	ArtifactID   int64  `json:"artifact_id,omitempty"`
	RunID        int64  `json:"run_id,omitempty"`
	ArtifactName string `json:"artifact_name,omitempty"`
	Filename     string `json:"filename"`
	Size         int64  `json:"size"`
}

// ResolvePaperPDF finds paper.pdf at the commit root or from a confirmed Actions artifact built for that commit.
func ResolvePaperPDF(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, commit *git.Commit, canReadActions bool) (*PDFSource, error) {
	if commit == nil || gitRepo == nil {
		return nil, util.ErrNotExist
	}

	entry, err := commit.GetTreeEntryByPath(ctx, gitRepo, ManuscriptPDFPath)
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		return nil, fmt.Errorf("ResolvePaperPDF: %w", err)
	}
	if err == nil && (entry.IsRegular() || entry.IsExecutable()) {
		blob := entry.Blob(gitRepo)
		size := blob.Size(ctx)
		if setting.LFS.StartServer && size > 0 && size <= lfs.MetaFileMaxSize {
			if raw, readErr := blob.GetBlobBytes(ctx, lfs.MetaFileMaxSize); readErr == nil {
				if pointer, _ := lfs.ReadPointerFromBuffer(raw); pointer.IsValid() {
					size = pointer.Size
				}
			}
		}
		return &PDFSource{
			Kind:      "git",
			CommitSHA: commit.ID.String(),
			Filename:  ManuscriptPDFPath,
			Size:      size,
		}, nil
	}

	if !canReadActions || !setting.Actions.Enabled || repo == nil || !repo.UnitEnabled(ctx, unit.TypeActions) {
		return nil, util.ErrNotExist
	}

	var artifacts []*actions_model.ActionArtifact
	if err := db.GetEngine(ctx).Where(builder.Eq{
		"repo_id":    repo.ID,
		"commit_sha": commit.ID.String(),
		"status":     actions_model.ArtifactStatusUploadConfirmed,
	}).OrderBy("id DESC").Limit(20).Find(&artifacts); err != nil {
		return nil, fmt.Errorf("ResolvePaperPDF: %w", err)
	}

	now := timeutil.TimeStampNow()
	var fallback *actions_model.ActionArtifact
	for _, art := range artifacts {
		if art.ExpiredUnix > 0 && art.ExpiredUnix <= now {
			continue
		}
		if strings.EqualFold(art.ArtifactName, PDFArtifactName) {
			if src := inspectArtifactPDF(commit.ID.String(), art); src != nil {
				return src, nil
			}
		}
		if fallback == nil && strings.EqualFold(path.Base(art.ArtifactPath), ManuscriptPDFPath) {
			fallback = art
		}
	}
	if fallback != nil {
		if src := inspectArtifactPDF(commit.ID.String(), fallback); src != nil {
			return src, nil
		}
	}
	return nil, util.ErrNotExist
}

func inspectArtifactPDF(commitSHA string, art *actions_model.ActionArtifact) *PDFSource {
	if art == nil {
		return nil
	}
	size := art.FileSize
	if strings.Contains(art.ContentEncodingOrType, "/") {
		obj, err := storage.ActionsArtifacts.Open(art.StoragePath)
		if err != nil {
			return nil
		}
		defer obj.Close()
		reader, err := zip.NewReader(&readAtBySeeker{rs: obj}, art.FileSize)
		if err == nil {
			zf := findPDFZipEntry(reader)
			if zf == nil {
				return nil
			}
			size = int64(zf.UncompressedSize64)
		} else if !errors.Is(err, zip.ErrFormat) || !strings.EqualFold(path.Base(art.ArtifactPath), ManuscriptPDFPath) {
			return nil
		}
	}
	return &PDFSource{
		Kind:         "artifact",
		CommitSHA:    commitSHA,
		ArtifactID:   art.ID,
		RunID:        art.RunID,
		ArtifactName: art.ArtifactName,
		Filename:     ManuscriptPDFPath,
		Size:         size,
	}
}

// OpenPaperPDF opens a readable stream and reports exact byte length for a resolved PDFSource.
func OpenPaperPDF(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, src *PDFSource) (io.ReadCloser, int64, error) {
	if src == nil || repo == nil {
		return nil, 0, util.ErrNotExist
	}

	switch src.Kind {
	case "git":
		if gitRepo == nil {
			return nil, 0, util.ErrNotExist
		}
		commit, err := gitRepo.GetCommit(ctx, src.CommitSHA)
		if err != nil {
			return nil, 0, err
		}
		entry, err := commit.GetTreeEntryByPath(ctx, gitRepo, ManuscriptPDFPath)
		if err != nil {
			return nil, 0, err
		}
		if !entry.IsRegular() && !entry.IsExecutable() {
			return nil, 0, util.ErrNotExist
		}
		blob := entry.Blob(gitRepo)
		size := blob.Size(ctx)
		if setting.LFS.StartServer && size > 0 && size <= lfs.MetaFileMaxSize {
			if raw, readErr := blob.GetBlobBytes(ctx, lfs.MetaFileMaxSize); readErr == nil {
				if pointer, _ := lfs.ReadPointerFromBuffer(raw); pointer.IsValid() {
					if _, lfsErr := git_model.GetLFSMetaObjectByOid(ctx, repo.ID, pointer.Oid); lfsErr == nil {
						rc, openErr := lfs.ReadMetaObject(pointer)
						if openErr != nil {
							return nil, 0, fmt.Errorf("OpenPaperPDF: %w", openErr)
						}
						return rc, pointer.Size, nil
					}
				}
			}
		}
		rc, err := blob.DataAsync(ctx)
		if err != nil {
			return nil, 0, fmt.Errorf("OpenPaperPDF: %w", err)
		}
		return rc, size, nil

	case "artifact":
		art, exist, err := db.GetByID[actions_model.ActionArtifact](ctx, src.ArtifactID)
		if err != nil {
			return nil, 0, fmt.Errorf("OpenPaperPDF: %w", err)
		}
		if !exist || art.RepoID != repo.ID || art.Status != actions_model.ArtifactStatusUploadConfirmed {
			return nil, 0, util.ErrNotExist
		}
		obj, err := storage.ActionsArtifacts.Open(art.StoragePath)
		if err != nil {
			return nil, 0, fmt.Errorf("OpenPaperPDF: %w", err)
		}
		if strings.Contains(art.ContentEncodingOrType, "/") {
			reader, zipErr := zip.NewReader(&readAtBySeeker{rs: obj}, art.FileSize)
			if zipErr == nil {
				zf := findPDFZipEntry(reader)
				if zf == nil {
					_ = obj.Close()
					return nil, 0, util.ErrNotExist
				}
				entryRC, openErr := zf.Open()
				if openErr != nil {
					_ = obj.Close()
					return nil, 0, fmt.Errorf("OpenPaperPDF: %w", openErr)
				}
				return &multiCloserReader{rc: entryRC, closers: []io.Closer{entryRC, obj}}, int64(zf.UncompressedSize64), nil
			}
			if !errors.Is(zipErr, zip.ErrFormat) {
				_ = obj.Close()
				return nil, 0, fmt.Errorf("OpenPaperPDF: %w", zipErr)
			}
		}
		if art.ContentEncodingOrType == actions_model.ContentEncodingV3Gzip {
			gz, gzErr := gzip.NewReader(obj)
			if gzErr != nil {
				_ = obj.Close()
				return nil, 0, fmt.Errorf("OpenPaperPDF: %w", gzErr)
			}
			return &multiCloserReader{rc: gz, closers: []io.Closer{gz, obj}}, art.FileSize, nil
		}
		return obj, art.FileSize, nil

	default:
		return nil, 0, util.ErrNotExist
	}
}

func findPDFZipEntry(reader *zip.Reader) *zip.File {
	var fallback *zip.File
	for _, f := range reader.File {
		if f.FileInfo().IsDir() {
			continue
		}
		baseName := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		if strings.EqualFold(baseName, ManuscriptPDFPath) {
			return f
		}
		if fallback == nil && strings.HasSuffix(strings.ToLower(baseName), ".pdf") {
			fallback = f
		}
	}
	return fallback
}

type readAtBySeeker struct {
	rs  io.ReadSeeker
	pos int64
}

func (r *readAtBySeeker) ReadAt(p []byte, off int64) (int, error) {
	if off != r.pos {
		if _, err := r.rs.Seek(off, io.SeekStart); err != nil {
			return 0, err
		}
	}
	n, err := io.ReadFull(r.rs, p)
	r.pos = off + int64(n)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return n, io.EOF
	}
	return n, err
}

type multiCloserReader struct {
	rc      io.Reader
	closers []io.Closer
}

func (m *multiCloserReader) Read(p []byte) (int, error) {
	return m.rc.Read(p)
}

func (m *multiCloserReader) Close() error {
	var firstErr error
	for _, c := range m.closers {
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
