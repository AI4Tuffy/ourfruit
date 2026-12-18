// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"cmp"
	"context"
	"slices"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/citationid"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

type ReadingReference struct {
	CiteKey        string
	Position       int
	PublishedUnix  timeutil.TimeStamp
	LatestVersion  int
	RevisionNumber int
	Retracted      bool
	Repo           *repo_model.Repository
	RevisionID     int64
	Title          string
	Summary        string
	Authors        []string
	Version        string
	Relation       paper_model.CitationRelation
	DOI            string
	ArXiv          string
}

func (ref *ReadingReference) WorkKey() string {
	if ref.Repo != nil {
		return citationid.PaperKey(ref.Repo.ID)
	}
	return citationid.ExternalKey(ref.DOI, ref.ArXiv)
}

// ReadingReferences interleaves readable papers and external publications in manuscript order.
func ReadingReferences(ctx context.Context, doer *user_model.User, repoID int64, revision *paper_model.Revision, refs []Reference) ([]*ReadingReference, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var legacy map[int64]map[int]int64
	ids := make([]int64, 0, len(refs))
	targets := make([]int64, len(refs))
	for i, ref := range refs {
		if ref.Paper == "" {
			continue
		}
		if ref.CitedRevisionID != nil {
			targets[i] = *ref.CitedRevisionID
		} else {
			// Older publications only recorded the selected revision in the citation graph.
			var err error
			if revision != nil && legacy == nil {
				legacy, err = citationTargets(ctx, revision.ID)
				if err != nil {
					return nil, err
				}
			}
			_, targets[i], err = resolveReferenceTarget(ctx, ref, legacy)
			if err != nil {
				return nil, err
			}
		}
		if targets[i] > 0 {
			ids = append(ids, targets[i])
		}
	}
	readable, err := readableRevisions(ctx, doer, repoID, ids)
	if err != nil {
		return nil, err
	}
	items := make([]*ReadingReference, 0, len(refs))
	for i, ref := range refs {
		if ref.Paper == "" {
			if doi := citationid.NormalizeDOI(ref.DOI); doi != "" {
				items = append(items, &ReadingReference{Position: i + 1, DOI: doi, CiteKey: ref.CiteKey})
			} else if id := citationid.NormalizeArXiv(ref.ArXiv); id != "" {
				items = append(items, &ReadingReference{Position: i + 1, ArXiv: id, CiteKey: ref.CiteKey})
			}
			continue
		}
		if item := readable[targets[i]]; item != nil {
			item.Position = i + 1
			item.CiteKey = ref.CiteKey
			item.Relation = ref.CitationRelation()
			if item.Relation.IsValid() {
				items = append(items, item)
				delete(readable, item.RevisionID)
			}
		}
	}
	return items, nil
}

func readableRevisions(ctx context.Context, doer *user_model.User, repoID int64, ids []int64) (map[int64]*ReadingReference, error) {
	readable := make(map[int64]*ReadingReference, len(ids))
	for batch := range slices.Chunk(ids, db.DefaultMaxInSize) {
		var rows []struct {
			RevisionID    int64
			RetractedUnix int64
			PublishedUnix timeutil.TimeStamp
			LatestVersion int
			RepoID        int64
			Version       int
			OwnerName     string
			Name          string
			Title         string
			Abstract      string
			Authors       []string `xorm:"JSON TEXT"`
		}
		accessible := builder.Select("id").From("repository").Where(repo_model.AccessibleRepositoryCondition(doer, unit.TypeCode))
		err := db.GetEngine(ctx).Table("paper_revision").
			Select("paper_revision.id AS revision_id, paper_revision.repo_id, paper_revision.version, paper_revision.retracted_unix, paper_revision.published_unix, (SELECT MAX(r.version) FROM paper_revision r WHERE r.repo_id = paper_revision.repo_id AND r.retracted_unix = 0) AS latest_version, repository.owner_name, repository.name, COALESCE(paper_manuscript.title, paper_metadata.title, repository.name) AS title, paper_metadata.authors, COALESCE(paper_manuscript.abstract, paper_metadata.abstract, '') AS abstract").
			Join("INNER", "repository", "repository.id = paper_revision.repo_id").
			Join("LEFT", "paper_metadata", "paper_metadata.repo_id = paper_revision.repo_id AND paper_metadata.latest_revision_id = paper_revision.id").
			Join("LEFT", "paper_manuscript", "paper_manuscript.revision_id = paper_revision.id AND paper_manuscript.repo_id = paper_revision.repo_id").
			Where(builder.In("paper_revision.repo_id", accessible)).
			And("paper_revision.repo_id <> ?", repoID).
			In("paper_revision.id", batch).Find(&rows)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.LatestVersion <= row.Version {
				row.LatestVersion = 0
			}
			readable[row.RevisionID] = &ReadingReference{
				Repo:      &repo_model.Repository{ID: row.RepoID, OwnerName: row.OwnerName, Name: row.Name},
				Retracted: row.RetractedUnix != 0, PublishedUnix: row.PublishedUnix, LatestVersion: row.LatestVersion,
				RevisionID: row.RevisionID, Version: FormatVersion(row.Version), RevisionNumber: row.Version,
				Title: cmp.Or(row.Title, row.Name), Authors: row.Authors, Summary: util.EllipsisDisplayString(row.Abstract, 240),
			}
		}
	}
	return readable, nil
}
