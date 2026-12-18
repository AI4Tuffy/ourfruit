// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
)

type Author struct {
	ID         int64 `xorm:"pk autoincr"`
	RepoID     int64 `xorm:"UNIQUE(byline) NOT NULL"`
	RevisionID int64 `xorm:"UNIQUE(byline) NOT NULL DEFAULT 0"`
	UserID     int64 `xorm:"UNIQUE(byline) INDEX NOT NULL"`
	Position   int
	Accepted   bool
	Creator    bool
	Name       string `xorm:"TEXT"`
	Login      string `xorm:"-"`
}

func (Author) TableName() string { return "paper_author" }

func init() { db.RegisterModel(new(Author)) }

func Authors(ctx context.Context, repoID, revisionID int64) ([]*Author, error) {
	var rows []*Author
	err := db.GetEngine(ctx).Where("repo_id=? AND revision_id=?", repoID, revisionID).Asc("position", "id").Find(&rows)
	return rows, err
}

type Invitation struct {
	OwnerName string
	Name      string
}

func Invitations(ctx context.Context, user *user_model.User, page db.ListOptions) ([]Invitation, int64, error) {
	rows := []Invitation{}
	q := db.GetEngine(ctx).Table("paper_author").Join("INNER", "repository", "repository.id=paper_author.repo_id").
		Where("paper_author.user_id=? AND paper_author.revision_id=0 AND paper_author.accepted=?", user.ID, false).
		In("paper_author.repo_id", accessibleRepoIDs(user)).Desc("paper_author.id")
	db.SetSessionPagination(q, &page)
	total, err := q.Select("repository.owner_name, repository.name").FindAndCount(&rows)
	return rows, total, err
}
