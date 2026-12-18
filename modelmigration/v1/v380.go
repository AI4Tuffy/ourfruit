// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"
	"net/url"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/references"
	"github.com/AI4Tuffy/ourfruit/modules/setting"

	"xorm.io/xorm"
)

func ClassifyPaperReports(_ context.Context, x base.EngineMigration) error {
	exists, err := x.IsTableExist("paper_verification")
	if err != nil || !exists {
		return err
	}
	type PaperVerification struct {
		Relation      string `xorm:"VARCHAR(24) NOT NULL DEFAULT 'unknown'"`
		LocalEvidence bool   `xorm:"NOT NULL DEFAULT false"`
	}
	if _, err = x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true, IgnoreConstrains: true}, new(PaperVerification)); err != nil {
		return err
	}
	type PaperAuthorship struct {
		ID                                              int64  `xorm:"pk autoincr"`
		RepoID                                          int64  `xorm:"INDEX NOT NULL"`
		RevisionID                                      int64  `xorm:"UNIQUE(author) NOT NULL"`
		UserID                                          int64  `xorm:"UNIQUE(author) NOT NULL"`
		Byline                                          string `xorm:"TEXT NOT NULL"`
		PublisherConfirmed, UserConfirmed, Declared     bool
		PublisherRemovalRequested, UserRemovalRequested bool
		ObservedCollaborator                            bool `xorm:"NOT NULL DEFAULT false"`
		UpdatedUnix                                     int64
	}
	if _, err = x.SyncWithOptions(xorm.SyncOptions{IgnoreDropIndices: true}, new(PaperAuthorship)); err != nil {
		return err
	}
	site, err := url.Parse(setting.AppURL)
	if err != nil {
		return err
	}
	s := x.NewSession()
	defer s.Close()
	if err = s.Begin(); err != nil {
		return err
	}
	if _, err = s.Exec("UPDATE paper_verification SET relation = 'publisher' WHERE EXISTS (SELECT 1 FROM paper_revision r WHERE r.id = paper_verification.revision_id AND r.publisher_id = paper_verification.user_id)"); err != nil {
		return err
	}
	if _, err = s.Exec(`INSERT INTO paper_authorship
		(repo_id, revision_id, user_id, byline, publisher_confirmed, user_confirmed, declared, publisher_removal_requested, user_removal_requested, observed_collaborator, updated_unix)
		SELECT repo_id, revision_id, user_id, '', false, false, false, false, false, true, MAX(updated_unix)
		FROM paper_verification WHERE relation = 'collaborator' GROUP BY repo_id, revision_id, user_id
		ON CONFLICT (revision_id,user_id) DO UPDATE SET observed_collaborator = true`); err != nil {
		return err
	}
	var after int64
	for {
		var rows []struct {
			ID, RepoID, DiscussionID               int64
			EvidenceURL, OwnerName, Name, CommitID string
		}
		err = s.Table("paper_verification").Alias("v").Join("INNER", "repository", "repository.id = v.repo_id").Join("INNER", "paper_revision", "paper_revision.id = v.revision_id").
			Select("v.id,v.repo_id,v.discussion_id,v.evidence_url,repository.owner_name,repository.name,paper_revision.commit_id").
			Where("v.id > ? AND v.evidence_url <> ''", after).Asc("v.id").Limit(100).Find(&rows)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			after = r.ID
			u, err := url.Parse(r.EvidenceURL)
			if err != nil {
				continue
			}
			owner, name, index, local := references.DiscussionURL(site, u)
			if !local {
				continue
			}
			if index > 0 && strings.EqualFold(owner, r.OwnerName) && strings.EqualFold(name, r.Name) {
				var issue struct{ ID int64 }
				ok, err := s.Table("issue").Join("INNER", "paper_discussion_anchor", "paper_discussion_anchor.issue_id = issue.id").
					Select("issue.id").Where("issue.repo_id = ? AND issue.`index` = ? AND paper_discussion_anchor.commit_id = ?", r.RepoID, index, r.CommitID).Get(&issue)
				if err != nil {
					return err
				}
				if ok && (r.DiscussionID == 0 || r.DiscussionID == issue.ID) {
					if _, err = s.Exec("UPDATE paper_verification SET discussion_id = ?, local_evidence = ? WHERE id = ?", issue.ID, true, r.ID); err != nil {
						return err
					}
					continue
				}
			}
			if _, err = s.Exec("UPDATE paper_verification SET local_evidence = ? WHERE id = ?", true, r.ID); err != nil {
				return err
			}
		}
	}
	return s.Commit()
}
