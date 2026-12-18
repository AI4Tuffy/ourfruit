// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"cmp"
	"errors"
	"math"
	"net/http"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"

	"xorm.io/builder"
)

type paperCitationItem struct {
	Repo                     *repo_model.Repository
	Summary                  *api.PaperReportSummary
	Title                    string
	Authors                  []string
	RevisionID               int64
	CitedID                  int64
	PublishedUnix, CitedUnix timeutil.TimeStamp
}

type paperCitationGroup struct {
	Relation paper_model.CitationRelation
	Items    []*paperCitationItem
	Percent  int
	Offset   float64
	Arc      float64
}

// Citations lists the papers citing this one and the papers its latest revision cites, or draws the papers around it as a graph.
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
		ctx.Data["PaperVersion"] = latest.Version
	}
	if ctx.IsSigned && ctx.Repo.Permission.CanWrite(unit.TypeCode) && ctx.Repo.Repository.CanContentChange() && !ctx.Repo.Repository.IsEmpty {
		head, err := ctx.Repo.GitRepo.GetBranchCommit(ctx, ctx.Repo.Repository.DefaultBranch)
		if err == nil {
			_, err = paper_service.ManuscriptEntry(ctx, ctx.Repo.GitRepo, head)
		}
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["CanEditPaperReferences"] = err == nil
	}

	citedBy, err := paper_model.FindPaperCitedBy(ctx, ctx.Doer, repoID)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	var references []*paper_service.ReadingReference
	if latest != nil {
		references, err = latestReadingReferences(ctx, latest)
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	ctx.Data["CitedByCount"] = len(citedBy)
	ctx.Data["ReferencesCount"] = len(references)

	tab := ctx.FormString("tab")
	if tab == "overlap" {
		if err := prepareCitationOverlap(ctx, latest, references); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.HTML(http.StatusOK, "paper/citations")
		return
	}
	showReferences := tab == "references"
	if tab != "cited_by" && !showReferences {
		graph, err := paper_service.BuildCitationGraph(ctx, ctx.Doer, ctx.Repo.Repository)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["CitationGraph"] = graph
		ctx.Data["CitationRelations"] = paper_model.PaperCitationRelations
		ctx.HTML(http.StatusOK, "paper/citations")
		return
	}

	ctx.Data["ShowReferences"] = showReferences
	if showReferences {
		ctx.Data["PaperReferences"] = references
		ids := make([]int64, 0, len(references))
		for _, item := range references {
			if item.RevisionID > 0 {
				ids = append(ids, item.RevisionID)
			}
		}
		ctx.Data["ReferenceSummaries"], err = citationReportSummaries(ctx, ids)
	} else {
		ctx.Data["CitationGroups"], err = newPaperCitationGroups(ctx, citedBy)
	}
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.HTML(http.StatusOK, "paper/citations")
}

type citationMatchView struct {
	Repo                  *repo_model.Repository
	Title                 string
	RevisionID            int64
	Total, Union, Percent int
	Shared                []*paper_service.ReadingReference
}

func prepareCitationOverlap(ctx *context.Context, latest *paper_model.Revision, refs []*paper_service.ReadingReference) error {
	overlap, err := paper_model.FindCitationOverlap(ctx, ctx.Doer, ctx.Repo.Repository.ID, 20)
	if err != nil {
		return err
	}
	ctx.Data["CitationOverlap"] = overlap
	if len(overlap.Matches) == 0 {
		return nil
	}
	if latest == nil || latest.ID != overlap.RevisionID {
		revision, err := paper_model.GetPaperRevisionByID(ctx, overlap.RevisionID)
		if err != nil {
			return err
		}
		refs, err = latestReadingReferences(ctx, revision)
		if err != nil {
			return err
		}
	}
	works := make(map[string]*paper_service.ReadingReference, len(refs))
	for _, ref := range refs {
		if key := ref.WorkKey(); !ref.Retracted && works[key] == nil {
			works[key] = ref
		}
	}
	ids := make([]int64, len(overlap.Matches))
	for i, match := range overlap.Matches {
		ids[i] = match.RepoID
	}
	repos, err := repo_model.GetRepositoriesMapByIDs(ctx, ids)
	if err != nil {
		return err
	}
	var rows []citationMatchView
	for _, match := range overlap.Matches {
		repo := repos[match.RepoID]
		if repo == nil {
			continue
		}
		union := overlap.Total + match.Total - len(match.Shared)
		row := citationMatchView{
			Repo: repo, Title: cmp.Or(match.Title, repo.Name), RevisionID: match.RevisionID,
			Total: match.Total, Union: union,
			Percent: int(math.Round(100 * float64(len(match.Shared)) / float64(union))),
		}
		for _, key := range match.Shared {
			if ref := works[key]; ref != nil {
				row.Shared = append(row.Shared, ref)
			}
		}
		rows = append(rows, row)
	}
	ctx.Data["CitationMatches"] = rows
	return nil
}

func latestReadingReferences(ctx *context.Context, revision *paper_model.Revision) ([]*paper_service.ReadingReference, error) {
	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, revision.CommitID)
	if err != nil {
		return nil, err
	}
	snapshot := &paper_service.Snapshot{Commit: commit, Revision: revision}
	manuscript, err := paper_service.ReadSnapshotManuscript(ctx, ctx.Repo.GitRepo, revision.RepoID, snapshot, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return nil, err
	}
	return paper_service.ReadingReferences(ctx, ctx.Doer, revision.RepoID, revision, manuscript.Metadata.References)
}

func citationReportSummaries(ctx *context.Context, ids []int64) (map[int64]*api.PaperReportSummary, error) {
	issuesReadable := builder.Expr("1=0")
	if paper_service.TokenCanReadReportDiscussions(ctx.Doer) {
		issuesReadable = builder.In("paper_verification.repo_id", builder.Select("id").From("repository").Where(repo_model.AccessibleRepositoryCondition(ctx.Doer, unit.TypeIssues)))
	}
	return paper_model.ReportSummaries(ctx, ids, issuesReadable)
}

func newPaperCitationGroups(ctx *context.Context, rows []*paper_model.Citation) ([]*paperCitationGroup, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	repoIDs := make([]int64, 0, len(rows))
	releaseIDs := make([]int64, 0, len(rows)*2)
	for _, row := range rows {
		repoIDs = append(repoIDs, row.RepoID)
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
	dates, err := paper_model.GetPaperRevisionDates(ctx, releaseIDs)
	if err != nil {
		return nil, err
	}

	summaries, err := citationReportSummaries(ctx, releaseIDs)
	if err != nil {
		return nil, err
	}
	byRelation := make(map[paper_model.CitationRelation][]*paperCitationItem)
	for _, row := range rows {
		otherRepo := repos[row.RepoID]
		if otherRepo == nil {
			continue
		}
		otherRelease, ownRelease := row.ReleaseID, row.CitedReleaseID
		item := &paperCitationItem{Repo: otherRepo, Summary: summaries[otherRelease], Title: otherRepo.Name, RevisionID: otherRelease, CitedID: ownRelease, PublishedUnix: dates[otherRelease], CitedUnix: dates[ownRelease]}
		if meta := metas[otherRepo.ID]; meta != nil {
			item.Title, item.Authors = meta.Title, meta.Authors
		}
		byRelation[row.Relation] = append(byRelation[row.Relation], item)
	}
	groups := make([]*paperCitationGroup, 0, len(byRelation))
	var offset float64
	for _, relation := range paper_model.PaperCitationRelations {
		items := byRelation[relation]
		if len(items) == 0 {
			continue
		}
		share := 100 * float64(len(items)) / float64(len(rows))
		gap := min(0.8, share/4)
		if len(byRelation) == 1 {
			gap = 0
		}
		groups = append(groups, &paperCitationGroup{
			Relation: relation, Items: items, Percent: int(math.Round(share)),
			Offset: offset, Arc: share - gap,
		})
		offset += share
	}
	return groups, nil
}

type citationSource struct {
	Title      string   `json:"title"`
	Published  string   `json:"published"`
	Revision   int64    `json:"revision"`
	Version    string   `json:"version"`
	Paragraphs []string `json:"paragraphs"`
}

func citationParagraphs(ctx *context.Context, rev *paper_model.Revision) (*citationSource, error) {
	commit, err := ctx.Repo.GitRepo.GetCommit(ctx, rev.CommitID)
	if err != nil {
		return nil, err
	}
	m, err := paper_service.ReadManuscript(ctx, ctx.Repo.GitRepo, commit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return nil, err
	}
	if m.TooLarge {
		return nil, util.ErrNotExist
	}
	rendered, err := paper_service.RenderManuscript(ctx, ctx.Repo.Repository, rev.CommitID, m, nil, nil)
	if err != nil {
		return nil, err
	}
	return &citationSource{
		Title: m.Metadata.Title, Published: rev.PublishedUnix.FormatDate(),
		Revision: rev.ID, Version: paper_service.FormatVersion(rev.Version), Paragraphs: rendered.Passages,
	}, nil
}

func CitationPassages(ctx *context.Context) {
	repoID := ctx.Repo.Repository.ID
	var rev *paper_model.Revision
	var err error
	if ctx.Req.URL.Query().Has("revision") {
		rev, err = paper_model.ResolvePaperRevision(ctx, repoID, ctx.FormInt64("revision"))
	} else {
		rev, err = paper_service.RevisionByVersion(ctx, repoID, ctx.FormString("version"))
	}
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	source, err := citationParagraphs(ctx, rev)
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	if to := ctx.FormInt("compare"); to > rev.Version {
		latest, err := paper_model.GetPaperRevisionByVersion(ctx, repoID, to)
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		current, err := citationParagraphs(ctx, latest)
		if err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		ctx.JSON(http.StatusOK, paper_service.PassageChanges(source.Paragraphs, current.Paragraphs))
		return
	}
	ctx.JSON(http.StatusOK, source)
}
