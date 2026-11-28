// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"errors"
	"net/http"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
)

type paperCitationItem struct {
	Repo       *repo_model.Repository
	Title      string
	Authors    []string
	RevisionID int64
	Version    string // the other paper's revision
	OwnVersion string // this paper's revision
}

type paperCitationGroup struct {
	Relation paper_model.CitationRelation
	Items    []*paperCitationItem
}

// Citations lists the papers citing this one and the papers its latest revision cites.
func Citations(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.paper.citations")
	ctx.Data["PageIsPaperCitations"] = true
	repoID := ctx.Repo.Repository.ID

	latest, err := paper_service.RevisionByVersion(ctx, repoID, "")
	if err != nil && !errors.Is(err, util.ErrNotExist) {
		ctx.ServerErrorAuto(err)
		return
	}
	if latest != nil {
		ctx.Data["PaperVersion"], err = paper_service.RevisionVersion(ctx, latest)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	citedBy, err := paper_model.FindPaperCitedBy(ctx, ctx.Doer, repoID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	var references []*paper_model.Citation
	if latest != nil {
		if references, err = paper_model.FindPaperReferences(ctx, ctx.Doer, latest.ID); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	ctx.Data["CitedByCount"] = len(citedBy)
	ctx.Data["ReferencesCount"] = len(references)

	showReferences := ctx.FormString("tab") == "references"
	ctx.Data["ShowReferences"] = showReferences
	rows := util.Iif(showReferences, references, citedBy)
	groups, err := newPaperCitationGroups(ctx, rows, showReferences)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["CitationGroups"] = groups
	ctx.HTML(http.StatusOK, "paper/citations")
}

func newPaperCitationGroups(ctx *context.Context, rows []*paper_model.Citation, references bool) ([]*paperCitationGroup, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	repoIDs := make([]int64, 0, len(rows))
	releaseIDs := make([]int64, 0, len(rows)*2)
	for _, row := range rows {
		repoIDs = append(repoIDs, util.Iif(references, row.CitedRepoID, row.RepoID))
		releaseIDs = append(releaseIDs, row.ReleaseID, row.CitedReleaseID)
	}
	repos, err := repo_model.GetRepositoriesMapByIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	metas, err := paper_model.GetPaperMetadataByRepoIDs(ctx, repoIDs)
	if err != nil {
		return nil, err
	}
	versions, err := paper_service.RevisionVersions(ctx, releaseIDs)
	if err != nil {
		return nil, err
	}

	byRelation := make(map[paper_model.CitationRelation][]*paperCitationItem)
	for _, row := range rows {
		otherRepo := repos[util.Iif(references, row.CitedRepoID, row.RepoID)]
		if otherRepo == nil {
			continue
		}
		otherRelease, ownRelease := util.Iif(references, row.CitedReleaseID, row.ReleaseID), util.Iif(references, row.ReleaseID, row.CitedReleaseID)
		item := &paperCitationItem{Repo: otherRepo, Title: otherRepo.Name, RevisionID: otherRelease, Version: versions[otherRelease], OwnVersion: versions[ownRelease]}
		if meta := metas[otherRepo.ID]; meta != nil {
			item.Title, item.Authors = meta.Title, meta.Authors
		}
		byRelation[row.Relation] = append(byRelation[row.Relation], item)
	}
	groups := make([]*paperCitationGroup, 0, len(byRelation))
	for _, relation := range paper_model.PaperCitationRelations {
		if items := byRelation[relation]; len(items) > 0 {
			groups = append(groups, &paperCitationGroup{Relation: relation, Items: items})
		}
	}
	return groups, nil
}
