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
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

const (
	ManuscriptPath    = "paper.md"
	MaterialsDir      = "materials"
	RevisionTagPrefix = "paper-"
)

type Metadata struct {
	Title    string   `yaml:"title" json:"title"`
	Authors  []string `yaml:"authors,omitempty" json:"authors"`
	Abstract string   `yaml:"abstract,omitempty" json:"abstract"`
}

type RevisionOptions struct {
	repo_model.FindReleasesOptions
}

func (RevisionOptions) ToOrders() string { return "published_unix DESC, id DESC" }

func Revisions(repoID int64) RevisionOptions {
	return RevisionOptions{repo_model.FindReleasesOptions{
		RepoID: repoID, IsPreRelease: optional.Some(false), HasSha1: optional.Some(true),
	}}
}

func FirstRevisionID(ctx context.Context, repoID int64) (int64, error) {
	var first repo_model.Release
	_, err := db.GetEngine(ctx).Where(Revisions(repoID).ToConds()).Asc("published_unix", "id").Cols("id").Get(&first)
	return first.ID, err
}

func IsPaperRevisionTag(tagName string) bool {
	sha, ok := strings.CutPrefix(tagName, RevisionTagPrefix)
	return ok && (git.IsStringValidObjectID(git.Sha1ObjectFormat, sha) || git.IsStringValidObjectID(git.Sha256ObjectFormat, sha))
}

func IsPaperRevision(rel *repo_model.Release) bool {
	return rel != nil && !rel.IsTag && !rel.IsDraft && IsPaperRevisionTag(rel.TagName)
}

func RevisionVersion(ctx context.Context, repoID int64, rel *repo_model.Release) (string, error) {
	olderCond := builder.Lt{"published_unix": rel.PublishedUnix}.Or(
		builder.Eq{"published_unix": rel.PublishedUnix}.And(builder.Lt{"id": rel.ID}),
	)
	count, err := db.GetEngine(ctx).Where(Revisions(repoID).ToConds().And(olderCond)).Count(new(repo_model.Release))
	if err != nil {
		return "", fmt.Errorf("RevisionVersion: %w", err)
	}
	return fmt.Sprintf("v%d", count+1), nil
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
