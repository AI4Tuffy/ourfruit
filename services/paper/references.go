// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

// RevisionByVersion finds the revision named like "v2", or the latest revision when version is empty.
func RevisionByVersion(ctx context.Context, repoID int64, version string) (*paper_model.Revision, error) {
	if version == "" {
		rev, err := paper_model.GetLatestPaperRevision(ctx, repoID)
		if err != nil {
			return nil, fmt.Errorf("RevisionByVersion: %w", err)
		}
		return rev, nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(version), "v"))
	if err != nil || n <= 0 {
		return nil, util.ErrNotExist
	}
	rev, err := paper_model.GetPaperRevisionByVersion(ctx, repoID, n)
	if err != nil {
		return nil, fmt.Errorf("RevisionByVersion: %w", err)
	}
	return rev, nil
}

// ResolveReference finds the cited paper revision; references to drafts, external DOIs or unknown papers resolve to nothing.
func ResolveReference(ctx context.Context, ref Reference) (*repo_model.Repository, *paper_model.Revision, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(ref.Paper), "/")
	if !ok || owner == "" || name == "" {
		return nil, nil, util.ErrNotExist
	}
	repo, err := repo_model.GetRepositoryByOwnerAndName(ctx, owner, name)
	if repo_model.IsErrRepoNotExist(err) {
		u, e := user_model.GetUserByName(ctx, owner)
		if user_model.IsErrUserNotExist(e) {
			return nil, nil, util.ErrNotExist
		}
		if e != nil {
			return nil, nil, e
		}
		id, e := repo_model.LookupRedirect(ctx, u.ID, name)
		if repo_model.IsErrRedirectNotExist(e) {
			return nil, nil, util.ErrNotExist
		}
		if e != nil {
			return nil, nil, e
		}
		repo, err = repo_model.GetRepositoryByID(ctx, id)
	}
	if err != nil {
		if repo_model.IsErrRepoNotExist(err) {
			return nil, nil, util.ErrNotExist
		}
		return nil, nil, err
	}
	rev, err := RevisionByVersion(ctx, repo.ID, strings.TrimSpace(ref.Version))
	if err != nil {
		return nil, nil, err
	}
	return repo, rev, nil
}

// IndexRevisionCitations records which published paper revisions the given revision cites.
func IndexRevisionCitations(ctx context.Context, repo *repo_model.Repository, gitRepo *git.Repository, rev *paper_model.Revision) error {
	commit, err := gitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return fmt.Errorf("IndexRevisionCitations: %w", err)
	}
	m, err := ReadManuscript(ctx, gitRepo, commit, setting.UI.MaxDisplayFileSize)
	if errors.Is(err, util.ErrNotExist) {
		return paper_model.ReplacePaperCitations(ctx, rev.ID, nil)
	}
	if err != nil {
		return fmt.Errorf("IndexRevisionCitations: %w", err)
	}

	citations := make([]*paper_model.Citation, 0, len(m.Metadata.References))
	seen := make(map[int64]bool)
	for _, ref := range m.Metadata.References {
		relation := paper_model.CitationRelation(util.IfZero(strings.ToLower(strings.TrimSpace(ref.Relation)), string(paper_model.PaperCitationCites)))
		if ref.Paper == "" || !relation.IsValid() {
			continue
		}
		citedRepo, citedRev, err := ResolveReference(ctx, ref)
		if errors.Is(err, util.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("IndexRevisionCitations: %w", err)
		}
		if citedRepo.ID == repo.ID || seen[citedRev.ID] {
			continue
		}
		seen[citedRev.ID] = true
		citations = append(citations, &paper_model.Citation{
			RepoID: repo.ID, ReleaseID: rev.ID, CitedRepoID: citedRepo.ID, CitedReleaseID: citedRev.ID, Relation: relation,
		})
	}
	return paper_model.ReplacePaperCitations(ctx, rev.ID, citations)
}
