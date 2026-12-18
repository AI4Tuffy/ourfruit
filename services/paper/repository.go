// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/paperfile"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

const (
	ManuscriptPath    = paperfile.BodyPath
	BodyFormatLaTeX   = "latex"
	MaterialsDir      = "materials"
	RevisionTagPrefix = paper_model.RevisionTagPrefix
)

type Metadata struct {
	MultiFile  bool        `yaml:"-" json:"multi_file,omitempty"`
	Keywords   []string    `yaml:"keywords,omitempty" json:"keywords,omitempty"`
	Language   string      `yaml:"language,omitempty" json:"language,omitempty"`
	Title      string      `yaml:"title" json:"title"`
	Authors    []string    `yaml:"authors,omitempty" json:"authors"`
	Abstract   string      `yaml:"abstract,omitempty" json:"abstract"`
	BodyFormat string      `yaml:"body_format,omitempty" json:"body_format,omitempty"`
	References []Reference `yaml:"references,omitempty" json:"references,omitempty"`
}

// Reference points either to a paper revision on this instance or to an external work.
type Reference paperfile.Reference

// Revisions returns filter options listing published paper revisions of a repository.
func Revisions(repoID int64) paper_model.FindRevisionsOptions {
	return paper_model.FindRevisionsOptions{RepoID: repoID}
}

func FirstRevisionID(ctx context.Context, repoID int64) (int64, error) {
	first, err := paper_model.GetPaperRevisionByVersion(ctx, repoID, 1)
	if errors.Is(err, util.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return first.ID, nil
}

func IsPaperRevisionTag(tagName string) bool {
	return paper_model.IsPaperRevisionTag(tagName)
}

func FormatVersion(version int) string {
	return fmt.Sprintf("v%d", version)
}

func PassageURL(baseURL, commit, section string) string {
	target := baseURL + "?paper_commit=" + commit
	if section != "" {
		target += "#" + (&url.URL{Fragment: section}).EscapedFragment()
	}
	return target
}

type Selection struct {
	Commit     string
	RevisionID int64
	Draft      bool
}

func Select(query url.Values) (Selection, error) {
	s := Selection{Commit: query.Get("paper_commit")}
	var err error
	if query.Has("draft") {
		s.Draft, err = strconv.ParseBool(query.Get("draft"))
		if err != nil {
			return s, util.ErrInvalidArgument
		}
	}
	if query.Has("revision") {
		s.RevisionID, err = strconv.ParseInt(query.Get("revision"), 10, 64)
		if err != nil || s.RevisionID <= 0 {
			return s, util.ErrInvalidArgument
		}
	}
	if s.Commit != "" && (s.RevisionID != 0 || s.Draft) || s.Draft && s.RevisionID != 0 {
		return s, util.ErrInvalidArgument
	}
	return s, nil
}

type Snapshot struct {
	Commit   *git.Commit
	Revision *paper_model.Revision
	Draft    bool
}

func Resolve(ctx context.Context, gitRepo *git.Repository, repoID int64, head *git.Commit, canReadRevisions bool, selection Selection) (*Snapshot, error) {
	if selection.Commit != "" {
		if head == nil || !git.IsStringValidObjectID(head.ID.Type(), selection.Commit) {
			return nil, util.ErrNotExist
		}
		commit, err := gitRepo.GetCommit(ctx, selection.Commit)
		if err != nil {
			return nil, err
		}
		if canReadRevisions {
			rev, err := paper_model.GetPaperRevisionByCommit(ctx, repoID, commit.ID.String())
			if err == nil {
				return &Snapshot{Commit: commit, Revision: rev}, nil
			}
			if !errors.Is(err, util.ErrNotExist) {
				return nil, err
			}
		}
		return &Snapshot{Commit: commit}, nil
	}
	var rev *paper_model.Revision
	if selection.RevisionID != 0 {
		if !canReadRevisions {
			return nil, util.ErrNotExist
		}
		var err error
		rev, err = paper_model.ResolvePaperRevision(ctx, repoID, selection.RevisionID)
		if err != nil {
			return nil, err
		}
	} else if canReadRevisions && !selection.Draft && head != nil {
		latest, err := paper_model.GetLatestPaperRevision(ctx, repoID)
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			return nil, err
		}
		if err == nil {
			rev = latest
		}
	}
	if rev == nil {
		return &Snapshot{Commit: head, Draft: true}, nil
	}
	if gitRepo == nil {
		return nil, util.ErrNotExist
	}
	commit, err := gitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return nil, err
	}
	if selection.RevisionID == 0 {
		_, err := ManuscriptEntry(ctx, gitRepo, commit)
		if errors.Is(err, util.ErrNotExist) {
			return &Snapshot{Commit: head, Draft: true}, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return &Snapshot{Commit: commit, Revision: rev}, nil
}

func IsMaterialPath(name string) bool {
	base := strings.ToLower(path.Base(name))
	return fs.ValidPath(name) && !strings.Contains(name, "\\") && !strings.Contains("/"+name, "/.") &&
		!util.IsReadmeFileName(base) && base != ManuscriptPath && base != "paper.pdf" && base != "paper.tex"
}

func Materials(ctx context.Context, repo *git.Repository, commit *git.Commit) (git.Entries, error) {
	if commit == nil {
		return nil, nil
	}
	dir, err := commit.GetTreeEntryByPath(ctx, repo, MaterialsDir)
	if errors.Is(err, util.ErrNotExist) || (err == nil && !dir.IsDir()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tree, err := repo.GetTree(ctx, dir.ID.String())
	if err != nil {
		return nil, err
	}
	files, err := tree.ListEntriesRecursiveWithSize(ctx, repo)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(files, func(entry *git.TreeEntry) bool {
		return !(entry.IsRegular() || entry.IsExecutable()) || !IsMaterialPath(entry.Name())
	}), nil
}

type Manuscript struct {
	Metadata Metadata
	Body     []byte
	TooLarge bool
	Invalid  bool
}

func ManuscriptEntry(ctx context.Context, repo *git.Repository, commit *git.Commit) (*git.TreeEntry, error) {
	if commit == nil {
		return nil, util.ErrNotExist
	}
	entry, err := commit.GetTreeEntryByPath(ctx, repo, ManuscriptPath)
	if err != nil {
		return nil, err
	}
	if !entry.IsRegular() && !entry.IsExecutable() {
		return nil, util.ErrNotExist
	}
	return entry, nil
}

func ReadManuscript(ctx context.Context, repo *git.Repository, commit *git.Commit, maxBytes int64) (*Manuscript, error) {
	entry, err := ManuscriptEntry(ctx, repo, commit)
	if err != nil {
		return nil, err
	}
	blob := entry.Blob(repo)
	if blob.Size(ctx) >= maxBytes {
		return &Manuscript{TooLarge: true}, nil
	}
	raw, err := blob.GetBlobBytes(ctx, maxBytes)
	if err != nil {
		return nil, err
	}
	meta, body, err := manuscriptFiles(ctx, repo, commit, raw, maxBytes)
	m := &Manuscript{Metadata: meta, Body: body}
	if err != nil {
		m.Metadata = Metadata{MultiFile: meta.MultiFile}
		m.Invalid = meta.MultiFile
	}
	return m, nil
}

func ReadLaTeXSource(ctx context.Context, repo *git.Repository, commit *git.Commit) ([]byte, error) {
	m, err := ReadManuscript(ctx, repo, commit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return nil, err
	}
	if m.Metadata.BodyFormat != BodyFormatLaTeX {
		return nil, util.ErrNotExist
	}
	return m.Body, nil
}

// A draft can advance before its database entry is refreshed. Never mix two snapshots.
func ReadSnapshotManuscript(ctx context.Context, repo *git.Repository, repoID int64, snapshot *Snapshot, maxBytes int64) (*Manuscript, error) {
	m, err := ReadManuscript(ctx, repo, snapshot.Commit, maxBytes)
	if err != nil || m.TooLarge || (!snapshot.Draft && snapshot.Revision == nil) {
		return m, err
	}
	var revisionID int64
	if snapshot.Revision != nil {
		revisionID = snapshot.Revision.ID
	}
	if err := m.Metadata.LoadByline(ctx, repoID, revisionID); err != nil {
		return nil, err
	}
	record, err := paper_model.GetManuscript(ctx, repoID, revisionID)
	if errors.Is(err, util.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if record.CommitID != snapshot.Commit.ID.String() {
		return m, nil
	}
	m.Metadata.Title = record.Title
	m.Metadata.Abstract = record.Abstract
	source := m.Metadata.References
	m.Metadata.References = make([]Reference, 0, len(record.References))
	for _, item := range record.References {
		ref := Reference{Paper: item.Paper, Version: item.Version, DOI: item.DOI, ArXiv: item.ArXiv, Relation: item.Relation}
		// Citation keys belong to the text of this exact commit.
		if item.Position > 0 && item.Position <= len(source) {
			ref.CiteKey = source[item.Position-1].CiteKey
		}
		if item.Paper != "" {
			ref.CitedRevisionID = &item.CitedRevisionID
		}
		m.Metadata.References = append(m.Metadata.References, ref)
	}
	return m, nil
}
