// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"fmt"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
)

type CitationOverlap struct {
	RevisionID int64
	Version    int
	Total      int
	Matches    []*CitationMatch
	Truncated  bool
}

type CitationMatch struct {
	RepoID, RevisionID int64
	Version, Total     int
	Title              string
	Shared             []string
}

// FindCitationOverlap compares distinct readable works in the latest non-retracted publications.
func FindCitationOverlap(ctx context.Context, doer *user_model.User, repoID int64, limit int) (*CitationOverlap, error) {
	visible, args, err := accessibleRepoIDs(doer).ToSQL()
	if err != nil {
		return nil, fmt.Errorf("FindCitationOverlap: %w", err)
	}
	limit = max(limit, 0)
	// Inline access checks and work filters so the source keys can drive indexed lookups.
	query := `SELECT * FROM (
		WITH readable AS NOT MATERIALIZED (` + visible + `),
		publications AS NOT MATERIALIZED (
			SELECT m.id, m.repo_id, m.revision_id, v.version
			FROM paper_manuscript m JOIN paper_revision v ON v.id = m.revision_id AND v.repo_id = m.repo_id
			WHERE EXISTS (SELECT 1 FROM readable a WHERE a.id = m.repo_id)
				AND m.revision_id = (SELECT MAX(r.id) FROM paper_revision r WHERE r.repo_id = m.repo_id AND r.retracted_unix = 0)
		),
		works AS NOT MATERIALIZED (
			SELECT w.manuscript_id, w.work_key, w.position
			FROM paper_reference w
			WHERE w.work_key <> '' AND (w.work_key NOT LIKE 'paper:%' OR EXISTS (
				SELECT 1 FROM paper_revision target
				WHERE target.id = w.cited_revision_id AND target.retracted_unix = 0
					AND w.work_key = 'paper:' || CAST(target.repo_id AS TEXT)
					AND EXISTS (SELECT 1 FROM readable a WHERE a.id = target.repo_id)
			))
		),
		source AS (SELECT * FROM publications WHERE repo_id = ?),
		source_works AS (
			SELECT w.work_key, MIN(w.position) AS first_position
			FROM source s JOIN works w ON w.manuscript_id = s.id
			GROUP BY w.work_key
		),
		ranked AS (
			SELECT p.id, p.repo_id, p.revision_id, p.version, COUNT(DISTINCT w.work_key) AS shared_count
			FROM source_works s JOIN works w ON w.work_key = s.work_key
			JOIN publications p ON p.id = w.manuscript_id
			WHERE p.repo_id <> ?
			GROUP BY p.id, p.repo_id, p.revision_id, p.version
			ORDER BY shared_count DESC, p.repo_id LIMIT ?
		),
		selected AS MATERIALIZED (
			SELECT r.*, (SELECT COUNT(DISTINCT w.work_key) FROM works w WHERE w.manuscript_id = r.id) AS total
			FROM ranked r ORDER BY r.shared_count DESC, r.repo_id LIMIT ?
		),
		details AS (
			SELECT DISTINCT p.id, p.repo_id, p.revision_id, p.version, p.total, p.shared_count, s.work_key, s.first_position
			FROM selected p JOIN works w ON w.manuscript_id = p.id JOIN source_works s ON s.work_key = w.work_key
		)
		SELECT src.revision_id AS source_revision_id, src.version AS source_version,
			(SELECT COUNT(*) FROM source_works) AS source_total, (SELECT COUNT(*) FROM ranked) AS match_count,
			d.repo_id, d.revision_id, d.version, d.total, m.title, d.work_key, d.shared_count, d.first_position
		FROM source src LEFT JOIN details d ON TRUE
		LEFT JOIN paper_manuscript m ON m.id = d.id
	) result ORDER BY shared_count DESC, repo_id, first_position`
	var rows []struct {
		SourceRevisionID                       int64
		SourceVersion, SourceTotal, MatchCount int
		RepoID, RevisionID                     int64
		Version, Total                         int
		Title, WorkKey                         string
	}
	if err := db.GetEngine(ctx).SQL(query, append(args, repoID, repoID, limit+1, limit)...).Find(&rows); err != nil {
		return nil, fmt.Errorf("FindCitationOverlap: %w", err)
	}
	out := &CitationOverlap{}
	if len(rows) == 0 {
		return out, nil
	}
	out.RevisionID, out.Version, out.Total = rows[0].SourceRevisionID, rows[0].SourceVersion, rows[0].SourceTotal
	out.Truncated = rows[0].MatchCount > limit
	var match *CitationMatch
	for _, row := range rows {
		if row.RepoID == 0 {
			continue
		}
		if match == nil || match.RepoID != row.RepoID {
			match = &CitationMatch{RepoID: row.RepoID, RevisionID: row.RevisionID, Version: row.Version, Total: row.Total, Title: row.Title}
			out.Matches = append(out.Matches, match)
		}
		match.Shared = append(match.Shared, row.WorkKey)
	}
	return out, nil
}
