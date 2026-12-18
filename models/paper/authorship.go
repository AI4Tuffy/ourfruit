// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

type Authorship struct {
	ObservedCollaborator      bool   `xorm:"NOT NULL DEFAULT false"`
	ID                        int64  `xorm:"pk autoincr"`
	RepoID                    int64  `xorm:"INDEX NOT NULL"`
	RevisionID                int64  `xorm:"UNIQUE(author) NOT NULL"`
	UserID                    int64  `xorm:"UNIQUE(author) NOT NULL"`
	Byline                    string `xorm:"TEXT NOT NULL"`
	PublisherRemovalRequested bool
	UserRemovalRequested      bool
	PublisherConfirmed        bool
	UserConfirmed             bool
	Declared                  bool
	UpdatedUnix               timeutil.TimeStamp `xorm:"updated"`
}

func (Authorship) TableName() string { return "paper_authorship" }

func (a Authorship) relation(role string) string {
	switch {
	case a.UserConfirmed && a.PublisherConfirmed:
		return "coauthor"
	case role == "publisher" || role == "collaborator":
		return role
	case a.Declared || a.UserConfirmed:
		return "declared_coauthor"
	default:
		return "unknown"
	}
}

func getAuthorship(ctx context.Context, revisionID, userID int64) (*Authorship, error) {
	a := &Authorship{RevisionID: revisionID, UserID: userID}
	_, err := db.GetEngine(ctx).Where("revision_id = ? AND user_id = ?", revisionID, userID).Get(a)
	return a, err
}

func RevisionRelation(ctx context.Context, revisionID, userID int64, role string) (string, error) {
	a, err := getAuthorship(ctx, revisionID, userID)
	if err != nil {
		return "", err
	}
	if a.ObservedCollaborator && role == "unknown" {
		role = "collaborator"
	}
	return a.relation(role), nil
}

func ListAuthorships(ctx context.Context, revisionID, viewerID, publisherID int64, page db.ListOptions) ([]*Authorship, int64, error) {
	var rows []*Authorship
	q := db.GetEngine(ctx).Where("revision_id = ? AND (byline <> '' OR declared)", revisionID)
	if viewerID != publisherID || viewerID == 0 {
		q.And("user_id = ?", viewerID)
	}
	db.SetSessionPagination(q, &page)
	n, err := q.Asc("id").FindAndCount(&rows)
	return rows, n, err
}

func saveAuthorship(ctx context.Context, a *Authorship) error {
	if a.ID == 0 {
		_, err := db.GetEngine(ctx).Insert(a)
		return err
	}
	_, err := db.GetEngine(ctx).ID(a.ID).Cols("byline", "observed_collaborator", "publisher_confirmed", "user_confirmed", "declared", "publisher_removal_requested", "user_removal_requested").Update(a)
	return err
}

func ConfirmAuthorship(ctx context.Context, rev *Revision, doerID, userID int64, byline string) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		if err := lockRevision(ctx, rev.RepoID, rev.ID, false); err != nil {
			return err
		}
		a, err := getAuthorship(ctx, rev.ID, userID)
		if err != nil {
			return err
		}
		if a.Byline != "" && a.Byline != byline {
			return util.ErrAlreadyExist
		}
		a.RepoID, a.Byline = rev.RepoID, byline
		switch doerID {
		case userID:
			a.UserConfirmed = true
			a.UserRemovalRequested = false
		case rev.PublisherID:
			a.PublisherConfirmed = true
			a.PublisherRemovalRequested = false
		default:
			return util.ErrPermissionDenied
		}
		return saveAuthorship(ctx, a)
	})
}

func RemoveAuthorship(ctx context.Context, rev *Revision, doerID, userID int64) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		if err := lockRevision(ctx, rev.RepoID, rev.ID, false); err != nil {
			return err
		}
		a, err := getAuthorship(ctx, rev.ID, userID)
		if err != nil {
			return err
		}
		if doerID != userID && doerID != rev.PublisherID {
			return util.ErrPermissionDenied
		}
		if a.ID == 0 {
			return nil
		}
		if a.UserConfirmed && a.PublisherConfirmed {
			if doerID == userID {
				a.UserRemovalRequested = true
			} else {
				a.PublisherRemovalRequested = true
			}
			if !a.UserRemovalRequested || !a.PublisherRemovalRequested {
				return saveAuthorship(ctx, a)
			}
		} else if doerID != userID && (a.Declared || a.UserConfirmed) {
			a.PublisherConfirmed = false
			return saveAuthorship(ctx, a)
		}
		if a.ObservedCollaborator {
			return saveAuthorship(ctx, &Authorship{ID: a.ID, ObservedCollaborator: true})
		}
		_, err = db.GetEngine(ctx).ID(a.ID).Delete(new(Authorship))
		return err
	})
}
