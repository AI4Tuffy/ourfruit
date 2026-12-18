// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"
	"slices"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"xorm.io/builder"
)

// RevisionID is zero for the working draft.
type Manuscript struct {
	ID         int64       `xorm:"pk autoincr"`
	RepoID     int64       `xorm:"UNIQUE(snapshot) NOT NULL"`
	RevisionID int64       `xorm:"UNIQUE(snapshot) NOT NULL DEFAULT 0"`
	CommitID   string      `xorm:"VARCHAR(64) NOT NULL"`
	Title      string      `xorm:"TEXT NOT NULL"`
	Abstract   string      `xorm:"TEXT NOT NULL"`
	References []Reference `xorm:"-"`
}

type Reference struct {
	ID              int64  `xorm:"pk autoincr"`
	ManuscriptID    int64  `xorm:"UNIQUE(entry) NOT NULL"`
	Position        int    `xorm:"UNIQUE(entry) NOT NULL"`
	Paper           string `xorm:"TEXT NOT NULL"`
	Version         string `xorm:"TEXT NOT NULL"`
	Relation        string `xorm:"TEXT NOT NULL"`
	DOI             string `xorm:"'doi' TEXT NOT NULL"`
	ArXiv           string `xorm:"'arxiv' TEXT NOT NULL DEFAULT ''"`
	WorkKey         string `xorm:"INDEX TEXT NOT NULL DEFAULT ''"`
	CitedRevisionID int64  `xorm:"INDEX NOT NULL DEFAULT 0"`
}

func (Manuscript) TableName() string { return "paper_manuscript" }
func (Reference) TableName() string  { return "paper_reference" }

func init() {
	db.RegisterModel(new(Manuscript))
	db.RegisterModel(new(Reference))
}

func SaveManuscript(ctx context.Context, m *Manuscript) error {
	if m == nil || m.RepoID <= 0 || m.RevisionID < 0 || m.CommitID == "" {
		return util.ErrInvalidArgument
	}
	return db.WithTx(ctx, func(ctx context.Context) error {
		sess := db.GetEngine(ctx)
		// Lock the parent row before replacing its references. Published snapshots are immutable.
		result, err := sess.Exec(`INSERT INTO paper_manuscript (repo_id, revision_id, commit_id, title, abstract)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (repo_id, revision_id) DO UPDATE SET
			commit_id = excluded.commit_id, title = excluded.title, abstract = excluded.abstract
			WHERE paper_manuscript.revision_id = 0 AND (paper_manuscript.commit_id <> excluded.commit_id
				OR (paper_manuscript.title = '' AND excluded.title <> ''))`,
			m.RepoID, m.RevisionID, m.CommitID, m.Title, m.Abstract)
		if err != nil {
			return fmt.Errorf("SaveManuscript: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("SaveManuscript: %w", err)
		}
		var stored Manuscript
		has, err := sess.Cols("id", "commit_id").Where("repo_id = ? AND revision_id = ?", m.RepoID, m.RevisionID).Get(&stored)
		if err != nil {
			return fmt.Errorf("SaveManuscript: %w", err)
		}
		if !has || stored.CommitID != m.CommitID {
			return util.ErrAlreadyExist
		}
		m.ID = stored.ID
		if changed == 0 {
			return nil
		}
		if _, err := sess.Where("manuscript_id = ?", m.ID).Delete(new(Reference)); err != nil {
			return fmt.Errorf("SaveManuscript: %w", err)
		}
		refs := slices.Clone(m.References)
		for i := range refs {
			refs[i].ID = 0
			refs[i].ManuscriptID = m.ID
			refs[i].Position = i + 1
		}
		for batch := range slices.Chunk(refs, db.DefaultMaxInSize) {
			if _, err := sess.Insert(&batch); err != nil {
				return fmt.Errorf("SaveManuscript: %w", err)
			}
		}
		return nil
	})
}

func GetManuscript(ctx context.Context, repoID, revisionID int64) (*Manuscript, error) {
	var rows []struct {
		Manuscript Manuscript `xorm:"extends"`
		Reference  Reference  `xorm:"extends"`
	}
	err := db.GetEngine(ctx).Table("paper_manuscript").
		Join("LEFT", "paper_reference", "paper_reference.manuscript_id = paper_manuscript.id").
		Where("paper_manuscript.repo_id = ? AND paper_manuscript.revision_id = ?", repoID, revisionID).
		Asc("paper_reference.position").Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("GetManuscript: %w", err)
	}
	if len(rows) == 0 {
		return nil, util.ErrNotExist
	}
	m := rows[0].Manuscript
	for _, row := range rows {
		if row.Reference.ManuscriptID != 0 {
			m.References = append(m.References, row.Reference)
		}
	}
	return &m, nil
}

func DeleteDraftManuscript(ctx context.Context, repoID int64) error {
	return deleteManuscripts(ctx, repoID, true)
}

func DeleteManuscriptsByRepoID(ctx context.Context, repoID int64) error {
	return deleteManuscripts(ctx, repoID, false)
}

func deleteManuscripts(ctx context.Context, repoID int64, draftOnly bool) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		sess := db.GetEngine(ctx)
		var ids []int64
		if err := sess.SQL("DELETE FROM paper_manuscript WHERE repo_id = ? AND (revision_id = 0 OR ?) RETURNING id", repoID, !draftOnly).Find(&ids); err != nil {
			return fmt.Errorf("deleteManuscripts: %w", err)
		}
		for batch := range slices.Chunk(ids, db.DefaultMaxInSize) {
			if _, err := sess.In("manuscript_id", batch).Delete(new(Reference)); err != nil {
				return fmt.Errorf("deleteManuscripts: %w", err)
			}
		}
		if !draftOnly {
			revisions := builder.Select("id").From("paper_revision").Where(builder.Eq{"repo_id": repoID})
			if _, err := sess.In("cited_revision_id", revisions).Cols("cited_revision_id", "work_key").Update(new(Reference)); err != nil {
				return fmt.Errorf("deleteManuscripts: %w", err)
			}
		}
		return nil
	})
}
