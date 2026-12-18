// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/globallock"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

func StartByline(ctx context.Context, repoID int64, creator *user_model.User) error {
	return db.Insert(ctx, &paper_model.Author{RepoID: repoID, UserID: creator.ID, Accepted: true, Creator: true})
}

func authorRows(ctx context.Context, repoID, revisionID int64) ([]*paper_model.Author, error) {
	rows, err := paper_model.Authors(ctx, repoID, revisionID)
	if err != nil || revisionID != 0 || len(rows) == 0 {
		return rows, err
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.UserID
	}
	users, err := user_model.GetUserByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*user_model.User{}
	for _, u := range users {
		byID[u.ID] = u
	}
	for _, row := range rows {
		if u := byID[row.UserID]; u != nil {
			row.Name, row.Login = u.DisplayName(), u.Name
		}
	}
	return rows, nil
}

func canManage(rows []*paper_model.Author, doer *user_model.User, perm access_model.Permission) bool {
	return perm.IsAdmin() || perm.CanWrite(unit.TypeCode) && slices.ContainsFunc(rows, func(a *paper_model.Author) bool { return a.Creator && a.UserID == doer.ID })
}

func DraftAuthors(ctx context.Context, repoID int64, doer *user_model.User, perm access_model.Permission) ([]api.PaperAuthor, bool, error) {
	rows, err := authorRows(ctx, repoID, 0)
	if err != nil {
		return nil, false, err
	}
	manage := len(rows) > 0 && canManage(rows, doer, perm)
	items := []api.PaperAuthor{}
	for _, a := range rows {
		if a.Accepted || manage || a.UserID == doer.ID {
			items = append(items, api.PaperAuthor{Login: a.Login, Name: a.Name, Accepted: a.Accepted, Creator: a.Creator})
		}
	}
	return items, manage, nil
}

func ChangeAuthor(ctx context.Context, repo *repo_model.Repository, doer *user_model.User, perm access_model.Permission, opt api.PaperAuthorOption) error {
	if !repo.CanContentChange() || !perm.CanRead(unit.TypeCode) {
		return util.ErrPermissionDenied
	}
	return globallock.LockAndDo(ctx, manuscriptLockKey(repo.ID), func(ctx context.Context) error {
		err := db.WithTx(ctx, func(ctx context.Context) error {
			rows, err := authorRows(ctx, repo.ID, 0)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.authors_unavailable")
			}
			user := doer
			if opt.Action != "accept" && opt.Action != "decline" && opt.Action != "leave" {
				if !canManage(rows, doer, perm) {
					return util.ErrPermissionDenied
				}
				user, err = user_model.GetIndividualUserByName(ctx, strings.TrimPrefix(strings.TrimSpace(opt.Login), "@"))
				if err != nil {
					return err
				}
			}
			index := slices.IndexFunc(rows, func(a *paper_model.Author) bool { return a.UserID == user.ID })
			if opt.Action == "invite" {
				if index >= 0 {
					return util.ErrorWrapTranslatable(util.ErrAlreadyExist, "repo.paper.already_invited")
				}
				if !user.IsActive || user.ProhibitLogin || user_model.HasBlocking(ctx, doer.ID, user.ID) || user_model.HasBlocking(ctx, user.ID, doer.ID) || !access_model.CheckRepoUnitUser(ctx, repo, user, unit.TypeCode) {
					return util.ErrorWrapTranslatable(util.ErrPermissionDenied, "repo.paper.cannot_invite")
				}
				return db.Insert(ctx, &paper_model.Author{RepoID: repo.ID, UserID: user.ID, Position: rows[len(rows)-1].Position + 1})
			}
			if index < 0 {
				return util.ErrNotExist
			}
			row := rows[index]
			sess := db.GetEngine(ctx)
			switch opt.Action {
			case "accept":
				if row.Accepted {
					return util.ErrAlreadyExist
				}
				row.Accepted = true
				_, err = sess.ID(row.ID).Cols("accepted").Update(row)
			case "remove", "decline", "leave":
				if row.Creator || opt.Action == "decline" && row.Accepted || opt.Action == "leave" && !row.Accepted {
					return util.ErrInvalidArgument
				}
				_, err = sess.ID(row.ID).Delete(new(paper_model.Author))
			case "up", "down":
				step := 1
				if opt.Action == "up" {
					step = -1
				}
				other := index + step
				for other >= 0 && other < len(rows) && !rows[other].Accepted {
					other += step
				}
				if !row.Accepted || other < 0 || other >= len(rows) {
					return util.ErrInvalidArgument
				}
				next := rows[other]
				row.Position, next.Position = next.Position, row.Position
				if _, err = sess.ID(next.ID).Cols("position").Update(next); err == nil {
					_, err = sess.ID(row.ID).Cols("position").Update(row)
				}
			default:
				return util.ErrInvalidArgument
			}
			return err
		})
		if err != nil || opt.Action == "invite" || opt.Action == "decline" {
			return err
		}
		return syncPaperMetadata(ctx, repo, nil)
	})
}

func freezeAuthors(ctx context.Context, rev *paper_model.Revision, rows []*paper_model.Author) error {
	for _, row := range rows {
		if !row.Accepted {
			continue
		}
		row.ID, row.RevisionID = 0, rev.ID
		if err := db.Insert(ctx, row); err != nil {
			return err
		}
		if row.UserID != rev.PublisherID {
			if err := db.Insert(ctx, &paper_model.Authorship{RepoID: rev.RepoID, RevisionID: rev.ID, UserID: row.UserID, Byline: row.Name, UserConfirmed: true, PublisherConfirmed: true}); err != nil {
				return err
			}
		}
	}
	return nil
}
