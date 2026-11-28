// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/AI4Tuffy/ourfruit/models/db"
	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/lfs"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/storage"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

const (
	ManuscriptPDFPath       = "paper.pdf"
	MaxPDFBytes       int64 = 100 * 1024 * 1024
)

const (
	PDFSourceGit     = "git"
	PDFSourceArchive = "archive"
)

type PDFSource struct {
	Kind         string `json:"kind"`
	CommitSHA    string `json:"commit"`
	AttachmentID int64  `json:"attachment_id,omitempty"`
	Filename     string `json:"filename"`
	Size         int64  `json:"size"`
}

// ResolvePaperPDF finds paper.pdf at the commit root or archived with the revision published from that commit.
func ResolvePaperPDF(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, commit *git.Commit) (*PDFSource, error) {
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
			Kind:      PDFSourceGit,
			CommitSHA: commit.ID.String(),
			Filename:  ManuscriptPDFPath,
			Size:      size,
		}, nil
	}

	if repo == nil {
		return nil, util.ErrNotExist
	}
	archived, err := archivedRevisionPDF(ctx, repo.ID, commit.ID.String())
	if err == nil {
		return &PDFSource{Kind: PDFSourceArchive, CommitSHA: commit.ID.String(), AttachmentID: archived.ID, Filename: ManuscriptPDFPath, Size: archived.Size}, nil
	}
	if !errors.Is(err, util.ErrNotExist) {
		return nil, fmt.Errorf("ResolvePaperPDF: %w", err)
	}
	return nil, util.ErrNotExist
}

func archivedRevisionPDF(ctx context.Context, repoID int64, commitID string) (*repo_model.Attachment, error) {
	rev, err := paper_model.GetPaperRevisionByCommit(ctx, repoID, commitID)
	if err != nil {
		return nil, err
	}
	attach, has, err := db.Get[repo_model.Attachment](ctx, builder.Eq{"release_id": rev.ReleaseID, "name": ManuscriptPDFPath})
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, util.ErrNotExist
	}
	return attach, nil
}

// OpenPaperPDF opens a readable stream and reports exact byte length for a resolved PDFSource.
func OpenPaperPDF(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, src *PDFSource) (io.ReadCloser, int64, error) {
	if src == nil || repo == nil {
		return nil, 0, util.ErrNotExist
	}

	switch src.Kind {
	case PDFSourceGit:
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

	case PDFSourceArchive:
		attach, err := repo_model.GetAttachmentByID(ctx, src.AttachmentID)
		if err != nil {
			return nil, 0, err
		}
		if attach.RepoID != repo.ID {
			return nil, 0, util.ErrNotExist
		}
		rc, err := storage.Attachments.Open(attach.RelativePath())
		if err != nil {
			return nil, 0, fmt.Errorf("OpenPaperPDF: %w", err)
		}
		return rc, attach.Size, nil

	default:
		return nil, 0, util.ErrNotExist
	}
}
