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

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

const (
	ManuscriptPath    = "paper.md"
	MaterialsDir      = "materials"
	RevisionTagPrefix = "paper-"
)

type Metadata struct {
	Title      string      `yaml:"title" json:"title"`
	Authors    []string    `yaml:"authors,omitempty" json:"authors"`
	Abstract   string      `yaml:"abstract,omitempty" json:"abstract"`
	References []Reference `yaml:"references,omitempty" json:"references,omitempty"`
}

// Reference points either to a paper revision on this instance or to an external DOI.
type Reference struct {
	Paper    string `yaml:"paper,omitempty" json:"paper,omitempty"`
	Version  string `yaml:"version,omitempty" json:"version,omitempty"`
	Relation string `yaml:"relation,omitempty" json:"relation,omitempty"`
	DOI      string `yaml:"doi,omitempty" json:"doi,omitempty"`
}

type RevisionOptions struct {
	repo_model.FindReleasesOptions
}

func (opts RevisionOptions) ToConds() builder.Cond {
	return opts.FindReleasesOptions.ToConds().And(builder.In("id", repo_model.PaperRevisionReleaseIDs(opts.RepoID)))
}

func (RevisionOptions) ToOrders() string { return "published_unix DESC, id DESC" }

// Revisions lists the published paper revisions of a repository; other releases never count as revisions.
func Revisions(repoID int64) RevisionOptions {
	return RevisionOptions{repo_model.FindReleasesOptions{RepoID: repoID}}
}

func FirstRevisionID(ctx context.Context, repoID int64) (int64, error) {
	first, err := repo_model.GetPaperRevisionByVersion(ctx, repoID, 1)
	if errors.Is(err, util.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return first.ReleaseID, nil
}

func IsPaperRevisionTag(tagName string) bool {
	sha, ok := strings.CutPrefix(tagName, RevisionTagPrefix)
	return ok && (git.IsStringValidObjectID(git.Sha1ObjectFormat, sha) || git.IsStringValidObjectID(git.Sha256ObjectFormat, sha))
}

func IsPaperRevision(rel *repo_model.Release) bool {
	return rel != nil && !rel.IsTag && !rel.IsDraft && IsPaperRevisionTag(rel.TagName)
}

func FormatVersion(version int) string {
	return fmt.Sprintf("v%d", version)
}

func RevisionVersion(ctx context.Context, rel *repo_model.Release) (string, error) {
	rev, err := repo_model.GetPaperRevisionByReleaseID(ctx, rel.ID)
	if err != nil {
		return "", fmt.Errorf("RevisionVersion: %w", err)
	}
	return FormatVersion(rev.Version), nil
}

// RevisionVersions maps release IDs to version names like "v2".
func RevisionVersions(ctx context.Context, releaseIDs []int64) (map[int64]string, error) {
	numbers, err := repo_model.GetPaperRevisionVersions(ctx, releaseIDs)
	if err != nil {
		return nil, fmt.Errorf("RevisionVersions: %w", err)
	}
	versions := make(map[int64]string, len(numbers))
	for id, n := range numbers {
		versions[id] = FormatVersion(n)
	}
	return versions, nil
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
	Revision *repo_model.Release
	Draft    bool
}

func Resolve(ctx context.Context, gitRepo *git.Repository, repoID int64, head *git.Commit, canReadReleases bool, selection Selection) (*Snapshot, error) {
	if selection.Commit != "" {
		if head == nil || !git.IsStringValidObjectID(head.ID.Type(), selection.Commit) {
			return nil, util.ErrNotExist
		}
		commit, err := gitRepo.GetCommit(ctx, selection.Commit)
		if err != nil {
			return nil, err
		}
		return &Snapshot{Commit: commit}, nil
	}
	opts := Revisions(repoID)
	var release *repo_model.Release
	if selection.RevisionID != 0 {
		if !canReadReleases {
			return nil, util.ErrNotExist
		}
		var found bool
		var err error
		release, found, err = db.Get[repo_model.Release](ctx, opts.ToConds().And(builder.Eq{"id": selection.RevisionID}))
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, util.ErrNotExist
		}
	} else if canReadReleases && !selection.Draft && head != nil {
		opts.PageSize = 1
		releases, err := db.Find[repo_model.Release](ctx, &opts)
		if err != nil {
			return nil, err
		}
		if len(releases) > 0 {
			release = releases[0]
		}
	}
	if release == nil {
		return &Snapshot{Commit: head, Draft: true}, nil
	}
	if gitRepo == nil {
		return nil, util.ErrNotExist
	}
	commit, err := gitRepo.GetCommit(ctx, release.Sha1)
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
	return &Snapshot{Commit: commit, Revision: release}, nil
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
	files, err := tree.ListEntriesRecursiveFast(ctx, repo)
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
	m := &Manuscript{}
	body, err := markdown.ExtractMetadataBytes(raw, &m.Metadata)
	if err != nil {
		m.Metadata = Metadata{}
	}
	m.Body = body
	return m, nil
}
