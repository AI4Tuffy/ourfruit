// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

// RevisionByVersion finds the revision named like "v2", or the latest revision when version is empty.
func RevisionByVersion(ctx context.Context, repoID int64, version string) (*repo_model.Release, error) {
	if version == "" {
		opts := Revisions(repoID)
		opts.PageSize = 1
		releases, err := db.Find[repo_model.Release](ctx, &opts)
		if err != nil {
			return nil, fmt.Errorf("RevisionByVersion: %w", err)
		}
		if len(releases) == 0 {
			return nil, util.ErrNotExist
		}
		return releases[0], nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(version), "v"))
	if err != nil || n <= 0 {
		return nil, util.ErrNotExist
	}
	rev, err := repo_model.GetPaperRevisionByVersion(ctx, repoID, n)
	if err != nil {
		return nil, fmt.Errorf("RevisionByVersion: %w", err)
	}
	rel, err := repo_model.GetReleaseByID(ctx, rev.ReleaseID)
	if err != nil {
		return nil, fmt.Errorf("RevisionByVersion: %w", err)
	}
	return rel, nil
}

// ResolveReference finds the cited paper revision; references to drafts, external DOIs or unknown papers resolve to nothing.
func ResolveReference(ctx context.Context, ref Reference) (*repo_model.Repository, *repo_model.Release, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(ref.Paper), "/")
	if !ok || owner == "" || name == "" {
		return nil, nil, util.ErrNotExist
	}
	repo, err := repo_model.GetRepositoryByOwnerAndName(ctx, owner, name)
	if err != nil {
		if repo_model.IsErrRepoNotExist(err) {
			return nil, nil, util.ErrNotExist
		}
		return nil, nil, err
	}
	rel, err := RevisionByVersion(ctx, repo.ID, strings.TrimSpace(ref.Version))
	if err != nil {
		return nil, nil, err
	}
	return repo, rel, nil
}

// IndexRevisionCitations records which published paper revisions the given revision cites.
func IndexRevisionCitations(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, rel *repo_model.Release) error {
	commit, err := gitRepo.GetCommit(ctx, rel.Sha1)
	if err != nil {
		return fmt.Errorf("IndexRevisionCitations: %w", err)
	}
	m, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
	if errors.Is(err, util.ErrNotExist) {
		return repo_model.ReplacePaperCitations(ctx, rel.ID, nil)
	}
	if err != nil {
		return fmt.Errorf("IndexRevisionCitations: %w", err)
	}

	citations := make([]*repo_model.PaperCitation, 0, len(m.Metadata.References))
	seen := make(map[int64]bool)
	for _, ref := range m.Metadata.References {
		relation := repo_model.PaperCitationRelation(util.IfZero(strings.ToLower(strings.TrimSpace(ref.Relation)), string(repo_model.PaperCitationCites)))
		if ref.Paper == "" || !relation.IsValid() {
			continue
		}
		citedRepo, citedRel, err := ResolveReference(ctx, ref)
		if errors.Is(err, util.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("IndexRevisionCitations: %w", err)
		}
		if citedRepo.ID == repo.ID || seen[citedRel.ID] {
			continue
		}
		seen[citedRel.ID] = true
		citations = append(citations, &repo_model.PaperCitation{
			RepoID: repo.ID, ReleaseID: rel.ID, CitedRepoID: citedRepo.ID, CitedReleaseID: citedRel.ID, Relation: relation,
		})
	}
	return repo_model.ReplacePaperCitations(ctx, rel.ID, citations)
}
