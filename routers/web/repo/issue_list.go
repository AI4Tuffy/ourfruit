// Copyright 2024 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"bytes"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/models/perm"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	unit_model "github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	issue_indexer "github.com/AI4Tuffy/ourfruit/modules/indexer/issues"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/routers/common"
	"github.com/AI4Tuffy/ourfruit/routers/web/shared/issue"
	shared_user "github.com/AI4Tuffy/ourfruit/routers/web/shared/user"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/convert"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	pull_service "github.com/AI4Tuffy/ourfruit/services/pull"
)

// SearchGlobalIssues searches for issues across the repositories that the user has access to
func SearchGlobalIssues(ctx *context.Context) {
	before, since, err := context.GetQueryBeforeSince(ctx.Base)
	if err != nil {
		ctx.HTTPError(http.StatusUnprocessableEntity, err.Error())
		return
	}

	isClosed := common.ParseIssueFilterStateIsClosed(ctx.FormString("state"))

	repoIDs, allPublic, err := common.SearchIssuesRepoIDs(ctx, common.SearchIssuesRepoIDsOptions{
		Doer:      ctx.Doer,
		OwnerName: ctx.FormString("owner"),
		TeamName:  ctx.FormString("team"),
	})
	if err != nil {
		if errors.Is(err, util.ErrNotExist) || errors.Is(err, util.ErrInvalidArgument) {
			ctx.HTTPError(http.StatusBadRequest, err.Error())
		} else {
			ctx.ServerErrorAuto(err)
		}
		return
	}

	keyword := ctx.FormTrim("q")
	isPull := common.ParseIssueFilterTypeIsPull(ctx.FormString("type"))

	var includedAnyLabels []int64
	{
		labels := ctx.FormTrim("labels")
		var includedLabelNames []string
		if len(labels) > 0 {
			includedLabelNames = strings.Split(labels, ",")
		}
		includedAnyLabels, err = issues_model.GetLabelIDsByNames(ctx, includedLabelNames)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	// this api is also used in UI,
	// so the default limit is set to fit UI needs
	limit := ctx.FormInt("limit")
	if limit == 0 {
		limit = setting.UI.IssuePagingNum
	} else if limit > setting.API.MaxResponseItems {
		limit = setting.API.MaxResponseItems
	}

	searchOpt := &issue_indexer.SearchOptions{
		Paginator: &db.ListOptions{
			Page:     ctx.FormInt("page"),
			PageSize: limit,
		},
		Keyword:             keyword,
		RepoIDs:             repoIDs,
		AllPublic:           allPublic,
		IsPull:              isPull,
		IsClosed:            isClosed,
		IncludedAnyLabelIDs: includedAnyLabels,
		SortBy:              issue_indexer.SortByCreatedDesc,
	}

	if since != 0 {
		searchOpt.UpdatedAfterUnix = optional.Some(since)
	}
	if before != 0 {
		searchOpt.UpdatedBeforeUnix = optional.Some(before)
	}

	if ctx.IsSigned {
		ctxUserID := ctx.Doer.ID
		if ctx.FormBool("created") {
			searchOpt.PosterID = strconv.FormatInt(ctxUserID, 10)
		}
		if ctx.FormBool("assigned") {
			searchOpt.AssigneeID = strconv.FormatInt(ctxUserID, 10)
		}
		if ctx.FormBool("mentioned") {
			searchOpt.MentionID = optional.Some(ctxUserID)
		}
		if ctx.FormBool("review_requested") {
			searchOpt.ReviewRequestedID = optional.Some(ctxUserID)
		}
		if ctx.FormBool("reviewed") {
			searchOpt.ReviewedID = optional.Some(ctxUserID)
		}
	}

	// FIXME: It's unsupported to sort by priority repo when searching by indexer,
	//        it's indeed an regression, but I think it is worth to support filtering by indexer first.
	_ = ctx.FormInt64("priority_repo_id")

	ids, total, err := issue_indexer.SearchIssues(ctx, searchOpt)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	issues, err := issues_model.GetIssuesByIDs(ctx, ids, true)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, convert.ToIssueList(ctx, ctx.Doer, issues))
}

func getUserIDForFilter(ctx *context.Context, queryName string) int64 {
	userName := ctx.FormString(queryName)
	if len(userName) == 0 {
		return 0
	}

	user, err := user_model.GetUserByName(ctx, userName)
	if user_model.IsErrUserNotExist(err) {
		ctx.ServerErrorAuto(err)
		return 0
	}

	if err != nil {
		ctx.HTTPError(http.StatusInternalServerError, err.Error())
		return 0
	}

	return user.ID
}

// SearchRepoIssuesJSON lists the issues of a repository
// This function was copied from API (decouple the web and API routes),
// it is only used by frontend to search some dependency or related issues
func SearchRepoIssuesJSON(ctx *context.Context) {
	before, since, err := context.GetQueryBeforeSince(ctx.Base)
	if err != nil {
		ctx.HTTPError(http.StatusUnprocessableEntity, err.Error())
		return
	}

	isClosed := common.ParseIssueFilterStateIsClosed(ctx.FormString("state"))
	keyword := ctx.FormTrim("q")

	isPull, ok := common.ParseIssueFilterTypeIsPullWithPermission(ctx.Repo.Permission, ctx.FormString("type"))
	if !ok {
		ctx.HTTPError(http.StatusForbidden, "no permission to read issues or pulls")
		return
	}

	// FIXME: we should be more efficient here
	createdByID := getUserIDForFilter(ctx, "created_by")
	if ctx.Written() {
		return
	}
	assignedByID := getUserIDForFilter(ctx, "assigned_by")
	if ctx.Written() {
		return
	}
	mentionedByID := getUserIDForFilter(ctx, "mentioned_by")
	if ctx.Written() {
		return
	}

	searchOpt := &issue_indexer.SearchOptions{
		Paginator: &db.ListOptions{
			Page:     ctx.FormInt("page"),
			PageSize: convert.ToCorrectPageSize(ctx.FormInt("limit")),
		},
		Keyword:  keyword,
		RepoIDs:  []int64{ctx.Repo.Repository.ID},
		IsPull:   isPull,
		IsClosed: isClosed,
		SortBy:   issue_indexer.SortByCreatedDesc,
	}

	if since != 0 {
		searchOpt.UpdatedAfterUnix = optional.Some(since)
	}
	if before != 0 {
		searchOpt.UpdatedBeforeUnix = optional.Some(before)
	}

	if createdByID > 0 {
		searchOpt.PosterID = strconv.FormatInt(createdByID, 10)
	}
	if assignedByID > 0 {
		searchOpt.AssigneeID = strconv.FormatInt(assignedByID, 10)
	}
	if mentionedByID > 0 {
		searchOpt.MentionID = optional.Some(mentionedByID)
	}

	ids, total, err := issue_indexer.SearchIssues(ctx, searchOpt)
	if err != nil {
		ctx.HTTPError(http.StatusInternalServerError, "SearchIssues", err.Error())
		return
	}
	issues, err := issues_model.GetIssuesByIDs(ctx, ids, true)
	if err != nil {
		ctx.HTTPError(http.StatusInternalServerError, "FindIssuesByIDs", err.Error())
		return
	}

	ctx.SetTotalCountHeader(total)
	ctx.JSON(http.StatusOK, convert.ToIssueList(ctx, ctx.Doer, issues))
}

func BatchDeleteIssues(ctx *context.Context) {
	issues := getActionIssues(ctx, perm.AccessModeWrite)
	if ctx.Written() {
		return
	}
	for _, issue := range issues {
		if err := issue_service.DeleteIssue(ctx, issue); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	ctx.JSONOK()
}

// UpdateIssueStatus change issue's status
func UpdateIssueStatus(ctx *context.Context) {
	issues := getActionIssues(ctx, perm.AccessModeWrite)
	if ctx.Written() {
		return
	}

	action := ctx.FormString("action")
	if action != "open" && action != "close" {
		ctx.JSONError("invalid action: " + action)
		return
	}

	if _, err := issues.LoadRepositories(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if err := issues.LoadPullRequests(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	for _, issue := range issues {
		if issue.IsPull && issue.PullRequest.HasMerged {
			continue
		}
		if action == "close" && !issue.IsClosed {
			if err := issue_service.CloseIssue(ctx, issue, ctx.Doer, ""); err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		} else if action == "open" && issue.IsClosed {
			if err := issue_service.ReopenIssue(ctx, issue, ctx.Doer, ""); err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
	}
	ctx.JSONOK()
}

func prepareIssueFilterExclusiveOrderScopes(ctx *context.Context, allLabels []*issues_model.Label) {
	scopeSet := make(map[string]bool)
	for _, label := range allLabels {
		scope := label.ExclusiveScope()
		if len(scope) > 0 && label.ExclusiveOrder > 0 {
			scopeSet[scope] = true
		}
	}
	scopes := slices.Collect(maps.Keys(scopeSet))
	sort.Strings(scopes)
	ctx.Data["ExclusiveLabelScopes"] = scopes
}

func prepareIssueFilterAndList(ctx *context.Context, isPullOption optional.Option[bool]) {
	var err error
	viewType := ctx.FormString("type")
	sortType := ctx.FormString("sort")
	types := []string{"all", "your_repositories", "assigned", "created_by", "mentioned", "review_requested", "reviewed_by"}
	if !util.SliceContainsString(types, viewType, true) {
		viewType = "all"
	}

	assigneeID := ctx.FormString("assignee")
	posterUsername := ctx.FormString("poster")
	posterUserID := shared_user.GetPossibleDoerUserIDByName(ctx, posterUsername)
	var mentionedID, reviewRequestedID, reviewedID int64

	if ctx.IsSigned {
		switch viewType {
		case "created_by":
			posterUserID = strconv.FormatInt(ctx.Doer.ID, 10)
		case "mentioned":
			mentionedID = ctx.Doer.ID
		case "assigned":
			assigneeID = strconv.FormatInt(ctx.Doer.ID, 10)
		case "review_requested":
			reviewRequestedID = ctx.Doer.ID
		case "reviewed_by":
			reviewedID = ctx.Doer.ID
		}
	}

	repo := ctx.Repo.Repository
	keyword := strings.Trim(ctx.FormString("q"), " ")
	if bytes.Contains([]byte(keyword), []byte{0x00}) {
		keyword = ""
	}

	preparedLabelFilter := issue.PrepareFilterIssueLabels(ctx, repo.ID, ctx.Repo.Owner)
	if ctx.Written() {
		return
	}

	prepareIssueFilterExclusiveOrderScopes(ctx, preparedLabelFilter.AllLabels)

	var keywordMatchedIssueIDs []int64
	var issueStats *issues_model.IssueStats
	statsOpts := &issues_model.IssuesOptions{
		RepoIDs:           []int64{repo.ID},
		LabelIDs:          preparedLabelFilter.SelectedLabelIDs,
		AssigneeID:        assigneeID,
		MentionedID:       mentionedID,
		PosterID:          posterUserID,
		ReviewRequestedID: reviewRequestedID,
		ReviewedID:        reviewedID,
		IsPull:            isPullOption,
		IssueIDs:          nil,
	}

	if keyword != "" {
		keywordMatchedIssueIDs, _, err = issue_indexer.SearchIssues(ctx, issue_indexer.ToSearchOptions(keyword, statsOpts))
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		if len(keywordMatchedIssueIDs) == 0 {
			// It did search with the keyword, but no issue found, just set issueStats to empty, then no need to do query again.
			issueStats = &issues_model.IssueStats{}
			// set keywordMatchedIssueIDs to empty slice, so we can distinguish it from "nil"
			keywordMatchedIssueIDs = []int64{}
		}
		statsOpts.IssueIDs = keywordMatchedIssueIDs
	}

	if issueStats == nil {
		// Either it did search with the keyword, and found some issues, it needs to get issueStats of these issues.
		// Or the keyword is empty, so it doesn't need issueIDs as filter, just get issueStats with statsOpts.
		issueStats, err = issues_model.GetIssueStats(ctx, statsOpts)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	state := ctx.FormString("state")
	if state == "" && issueStats.OpenCount == 0 && issueStats.ClosedCount != 0 {
		state = "all"
		if isPullOption.Value() {
			state = util.Iif(issueStats.MergedCount > 0, "merged", "unmerged")
		}
	}

	unmergedCount := issueStats.ClosedCount - issueStats.MergedCount
	listOpts := *statsOpts
	listOpts.IsClosed = common.ParseIssueFilterStateIsClosed(state)
	total := issueStats.OpenCount
	switch {
	case isPullOption.Value() && (state == "merged" || state == "unmerged"):
		listOpts.IsClosed = optional.Some(true)
		listOpts.HasMerged = optional.Some(state == "merged")
		total = util.Iif(listOpts.HasMerged.Value(), issueStats.MergedCount, unmergedCount)
	case !listOpts.IsClosed.Has():
		total += issueStats.ClosedCount
	case listOpts.IsClosed.Value():
		total = issueStats.ClosedCount
	default:
		state = "open"
	}
	page := max(ctx.FormInt("page"), 1)
	pager := context.NewPagerBuilder(ctx).TotalCount(total).PerPageLimit(setting.UI.IssuePagingNum).CurPage(page).Build()

	// prepare real issue list:
	var issues issues_model.IssueList
	if keywordMatchedIssueIDs == nil || len(keywordMatchedIssueIDs) > 0 {
		listOpts.Paginator = &db.ListOptions{
			Page:     pager.Paginator.Current(),
			PageSize: setting.UI.IssuePagingNum,
		}
		listOpts.SortType = sortType
		issueIDs, _, err := issues_model.IssueIDs(ctx, &listOpts)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		issues, err = issues_model.GetIssuesByIDs(ctx, issueIDs, true)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	approvalCounts, err := issues.GetApprovalCounts(ctx)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if ctx.IsSigned {
		if err := issues.LoadIsRead(ctx, ctx.Doer.ID); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	} else {
		for i := range issues {
			issues[i].IsRead = true
		}
	}

	commitStatuses, lastStatus, err := pull_service.GetIssuesAllCommitStatus(ctx, ctx.Doer, issues)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if err := issues.LoadAttributes(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.Data["Issues"] = issues
	ctx.Data["CommitLastStatus"] = lastStatus
	ctx.Data["CommitStatuses"] = commitStatuses

	// Get assignees.
	assigneeUsers, err := repo_model.GetRepoAssignees(ctx, repo)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Assignees"] = shared_user.MakeSelfOnTop(ctx.Doer, assigneeUsers)

	ctx.Data["IssueRefEndNames"], ctx.Data["IssueRefURLs"] = issue_service.GetRefEndNamesAndURLs(issues, ctx.Repo.RepoLink)

	ctx.Data["ApprovalCounts"] = func(issueID int64, typ string) int64 {
		counts, ok := approvalCounts[issueID]
		if !ok || len(counts) == 0 {
			return 0
		}
		reviewTyp := issues_model.ReviewTypeApprove
		switch typ {
		case "reject":
			reviewTyp = issues_model.ReviewTypeReject
		case "waiting":
			reviewTyp = issues_model.ReviewTypeRequest
		}
		for _, count := range counts {
			if count.Type == reviewTyp {
				return count.Count
			}
		}
		return 0
	}

	showArchivedLabels := ctx.FormBool("archived_labels")
	ctx.Data["ShowArchivedLabels"] = showArchivedLabels
	ctx.Data["IsRepoAdmin"] = ctx.Repo.Permission.IsAdmin()
	ctx.Data["IssueStats"] = issueStats
	ctx.Data["OpenCount"] = issueStats.OpenCount
	ctx.Data["ClosedCount"] = issueStats.ClosedCount
	if isPullOption.Value() {
		ctx.Data["MergedCount"] = issueStats.MergedCount
		ctx.Data["UnmergedCount"] = unmergedCount
	}
	ctx.Data["SelLabelIDs"] = preparedLabelFilter.SelectedLabelIDs
	ctx.Data["ViewType"] = viewType
	ctx.Data["SortType"] = sortType
	ctx.Data["AssigneeID"] = assigneeID
	ctx.Data["PosterUsername"] = posterUsername
	ctx.Data["Keyword"] = keyword
	ctx.Data["IsShowClosed"] = listOpts.IsClosed
	ctx.Data["State"] = state
	ctx.Data["Page"] = pager
}

func CanStartDiscussion(ctx *context.Context) bool {
	if ctx.Repo.Repository.IsArchived || !ctx.Repo.Permission.CanRead(unit_model.TypeIssues) {
		return false
	}
	restriction := ctx.Repo.Repository.MustGetUnit(ctx, unit_model.TypeIssues).IssuesConfig().CreationRestriction
	return issue_service.CheckCreationRestriction(ctx.Repo.Permission, unit_model.TypeIssues, restriction) == nil
}

func prepareRevisionActions(ctx *context.Context, canCreatePull bool) {
	repo := ctx.Repo
	if !ctx.IsSigned || repo.GitRepo == nil || !repo.Permission.CanRead(unit_model.TypeCode) {
		return
	}
	canEdit := canCreatePull && repo.Permission.CanWrite(unit_model.TypeCode)
	if !canEdit && !CanStartDiscussion(ctx) {
		return
	}
	commit, err := repo.GitRepo.GetBranchCommit(ctx, repo.Repository.DefaultBranch)
	if err == nil && !canEdit {
		var source *paper.Snapshot
		source, err = paper.Resolve(ctx, repo.GitRepo, repo.Repository.ID, commit, true, paper.Selection{Commit: ctx.FormString("paper_commit")})
		if err == nil {
			commit = source.Commit
		}
	}
	if err == nil {
		_, err = paper.ManuscriptEntry(ctx, repo.GitRepo, commit)
		if canEdit && errors.Is(err, util.ErrNotExist) {
			ctx.Data["CanStartManuscript"] = true
			return
		}
	}
	if err != nil {
		if !errors.Is(err, util.ErrNotExist) {
			log.Error("Checking manuscript for %s: %v", repo.Repository.FullName(), err)
		}
		return
	}
	if canEdit {
		ctx.Data["CanProposeDraft"] = true
	} else {
		ctx.Data["SuggestCommit"] = commit.ID.String()
	}
}

// Issues render issues page
func Issues(ctx *context.Context) {
	isPullList := ctx.PathParam("type") == "pulls"
	if isPullList {
		MustAllowPulls(ctx)
		if ctx.Written() {
			return
		}
		ctx.Data["Title"] = ctx.Tr("repo.pulls")
		ctx.Data["PageIsPullList"] = true
		canCreatePull := ctx.Repo.PullRequestCtx.CanCreateNewPull()
		prepareRevisionActions(ctx, canCreatePull)
		ctx.Data["RepositoryUploadEnabled"] = setting.Repository.Upload.Enabled
		ctx.Data["MaterialsDir"] = paper.MaterialsDir
		if canCreatePull && ctx.Repo.Permission.CanWrite(unit_model.TypeCode) {
			prepareRecentlyPushedNewBranches(ctx)
		}
	} else {
		MustEnableIssues(ctx)
		if ctx.Written() {
			return
		}
		ctx.Data["Title"] = ctx.Tr("repo.issues")
		ctx.Data["PageIsIssueList"] = true
		ctx.Data["NewIssueChooseTemplate"] = issue_service.HasTemplatesOrContactLinks(ctx, ctx.Repo.Repository, ctx.Repo.GitRepo)

		restriction := ctx.Repo.Repository.MustGetUnit(ctx, unit_model.TypeIssues).IssuesConfig().CreationRestriction
		err := issue_service.CheckCreationRestriction(ctx.Repo.Permission, unit_model.TypeIssues, restriction)
		ctx.Data["ShowNewIssueButton"] = !ctx.Repo.Repository.IsArchived && err == nil
	}

	prepareIssueFilterAndList(ctx, optional.Some(isPullList))
	if ctx.Written() {
		return
	}

	ctx.Data["CanWriteIssuesOrPulls"] = ctx.Repo.Permission.CanWriteIssuesOrPulls(isPullList)

	ctx.HTML(http.StatusOK, tplIssues)
}
