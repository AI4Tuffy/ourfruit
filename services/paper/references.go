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
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/citationid"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

func (ref Reference) CitationRelation() paper_model.CitationRelation {
	return paper_model.CitationRelation(util.IfZero(strings.ToLower(strings.TrimSpace(ref.Relation)), string(paper_model.PaperCitationCites)))
}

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
	repo, err := referenceRepository(ctx, ref.Paper)
	if err != nil {
		return nil, nil, err
	}
	rev, err := RevisionByVersion(ctx, repo.ID, strings.TrimSpace(ref.Version))
	if err != nil {
		return nil, nil, err
	}
	return repo, rev, nil
}

func referenceRepository(ctx context.Context, fullName string) (*repo_model.Repository, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(fullName), "/")
	if !ok || owner == "" || name == "" {
		return nil, util.ErrNotExist
	}
	repo, err := repo_model.GetRepositoryByOwnerAndName(ctx, owner, name)
	if repo_model.IsErrRepoNotExist(err) {
		u, e := user_model.GetUserByName(ctx, owner)
		if user_model.IsErrUserNotExist(e) {
			return nil, util.ErrNotExist
		}
		if e != nil {
			return nil, e
		}
		id, e := repo_model.LookupRedirect(ctx, u.ID, name)
		if repo_model.IsErrRedirectNotExist(e) {
			return nil, util.ErrNotExist
		}
		if e != nil {
			return nil, e
		}
		repo, err = repo_model.GetRepositoryByID(ctx, id)
	}
	if err != nil {
		if repo_model.IsErrRepoNotExist(err) {
			return nil, util.ErrNotExist
		}
		return nil, err
	}
	return repo, nil
}

// Older unversioned citations must keep the target recorded at publication.
func citationTargets(ctx context.Context, revisionID int64) (map[int64]map[int]int64, error) {
	var rows []struct {
		CitedRepoID, CitedReleaseID int64
		Version                     int
	}
	err := db.GetEngine(ctx).Table("paper_citation").
		Select("paper_citation.cited_repo_id, paper_citation.cited_release_id, paper_revision.version").
		Join("INNER", "paper_revision", "paper_revision.id = paper_citation.cited_release_id").
		Where("paper_citation.release_id = ?", revisionID).Asc("paper_revision.version").Find(&rows)
	if err != nil {
		return nil, err
	}
	targets := make(map[int64]map[int]int64)
	for _, row := range rows {
		if targets[row.CitedRepoID] == nil {
			targets[row.CitedRepoID] = make(map[int]int64)
		}
		targets[row.CitedRepoID][row.Version] = row.CitedReleaseID
		targets[row.CitedRepoID][0] = row.CitedReleaseID
	}
	return targets, nil
}

func resolveReferenceTarget(ctx context.Context, ref Reference, targets map[int64]map[int]int64) (repoID, revisionID int64, err error) {
	repo, err := referenceRepository(ctx, ref.Paper)
	if errors.Is(err, util.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	version := strings.TrimSpace(ref.Version)
	if targets != nil {
		number := 0
		if version != "" {
			number, err = strconv.Atoi(strings.TrimPrefix(strings.ToLower(version), "v"))
			if err != nil || number < 1 {
				return 0, 0, nil
			}
		}
		return repo.ID, targets[repo.ID][number], nil
	}
	cited, err := RevisionByVersion(ctx, repo.ID, version)
	if errors.Is(err, util.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	return repo.ID, cited.ID, nil
}

func saveManuscriptSnapshot(ctx context.Context, repoID, revisionID int64, commitID string, meta Metadata, publishing bool) error {
	m := &paper_model.Manuscript{
		RepoID: repoID, RevisionID: revisionID, CommitID: commitID, Title: meta.Title, Abstract: meta.Abstract,
		References: make([]paper_model.Reference, len(meta.References)),
	}
	var targets map[int64]map[int]int64
	if !publishing && revisionID != 0 && len(meta.References) > 0 {
		var err error
		targets, err = citationTargets(ctx, revisionID)
		if err != nil {
			return err
		}
	}

	var citations []*paper_model.Citation
	seen := make(map[int64]bool)
	for i, ref := range meta.References {
		m.References[i] = paper_model.Reference{Paper: ref.Paper, Version: ref.Version, Relation: ref.Relation, DOI: ref.DOI, ArXiv: ref.ArXiv}
		if ref.Paper == "" {
			m.References[i].WorkKey = citationid.ExternalKey(ref.DOI, ref.ArXiv)
			continue
		}
		relation := ref.CitationRelation()
		if !relation.IsValid() {
			continue
		}
		citedRepoID, citedID, err := resolveReferenceTarget(ctx, ref, targets)
		if err != nil {
			return err
		}
		if citedID == 0 || citedRepoID == repoID {
			continue
		}
		m.References[i].CitedRevisionID = citedID
		m.References[i].WorkKey = citationid.PaperKey(citedRepoID)
		if publishing && !seen[citedID] {
			seen[citedID] = true
			citations = append(citations, &paper_model.Citation{
				RepoID: repoID, ReleaseID: revisionID, CitedRepoID: citedRepoID, CitedReleaseID: citedID, Relation: relation,
			})
		}
	}
	if err := paper_model.SaveManuscript(ctx, m); err != nil {
		return err
	}
	if publishing {
		if err := paper_model.ReplacePaperCitations(ctx, revisionID, citations); err != nil {
			return err
		}
		// A missed push notification must not leave the working draft behind the publication.
		m.ID, m.RevisionID = 0, 0
		return paper_model.SaveManuscript(ctx, m)
	}
	return nil
}
