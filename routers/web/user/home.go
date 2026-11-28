// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package user

import (
	"bytes"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	activities_model "github.com/AI4Tuffy/ourfruit/models/activities"
	asymkey_model "github.com/AI4Tuffy/ourfruit/models/asymkey"
	"github.com/AI4Tuffy/ourfruit/models/db"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/base"
	"github.com/AI4Tuffy/ourfruit/modules/container"
	"github.com/AI4Tuffy/ourfruit/modules/indexer"
	issue_indexer "github.com/AI4Tuffy/ourfruit/modules/indexer/issues"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/routers/web/feed"
	"github.com/AI4Tuffy/ourfruit/routers/web/shared/issue"
	"github.com/AI4Tuffy/ourfruit/routers/web/shared/user"
	"github.com/AI4Tuffy/ourfruit/services/context"
	feed_service "github.com/AI4Tuffy/ourfruit/services/feed"
	issue_service "github.com/AI4Tuffy/ourfruit/services/issue"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	pull_service "github.com/AI4Tuffy/ourfruit/services/pull"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/go-chi/chi/v5"
	"xorm.io/builder"
)

const (
	tplDashboard templates.TplName = "user/dashboard/dashboard"
	tplIssues    templates.TplName = "user/dashboard/issues"
	tplProfile   templates.TplName = "user/profile"
)

// prepareDashboardContextUserOrgTeams finds out which context user dashboard is being viewed as .
func prepareDashboardContextUserOrgTeams(ctx *context.Context) *user_model.User {
	ctxUser := ctx.Doer
	orgName := ctx.PathParam("org")
	if len(orgName) > 0 {
		ctxUser = ctx.Org.Organization.AsUser()
		ctx.Data["Teams"] = ctx.Org.Teams
	}
	ctx.Data["ContextUser"] = ctxUser

	orgs, err := organization.GetUserOrgsList(ctx, ctx.Doer)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return nil
	}
	ctx.Data["Orgs"] = orgs

	return ctxUser
}

// Dashboard render the dashboard page
func Dashboard(ctx *context.Context) {
	ctxUser := prepareDashboardContextUserOrgTeams(ctx)
	if ctx.Written() {
		return
	}

	var (
		date = ctx.FormString("date")
		page = ctx.FormInt("page")
	)

	// Make sure page number is at least 1. Will be posted to ctx.Data.
	if page <= 1 {
		page = 1
	}

	ctx.Data["Title"] = ctxUser.DisplayName() + " - " + ctx.Locale.TrString("dashboard")
	ctx.Data["PageIsDashboard"] = true
	ctx.Data["PageIsNews"] = true
	ctx.Data["Date"] = date

	pageSize := setting.UI.FeedPagingNum
	feeds, count, err := feed_service.GetFeedsForDashboard(ctx, activities_model.GetFeedsOptions{
		RequestedUser:   ctxUser,
		RequestedTeam:   ctx.Org.Team,
		Actor:           ctx.Doer,
		IncludePrivate:  true,
		OnlyPerformedBy: false,
		IncludeDeleted:  false,
		Date:            ctx.FormString("date"),
		ListOptions:     db.ListOptions{Page: page, PageSize: pageSize},
	})
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	// FIXME: UNLIMITE-PAGING-ONE-MORE-ROW: here is still an edge case: when curRows==pagingNum, then the "next page" will be an empty page.
	// Ideally we should query one more row to determine if there is really a next page, but it's impossible in current framework.
	pager := context.NewPagerBuilder(ctx).TotalCount(count).PerPageLimit(pageSize).CurPage(page).Build().WithUnlimitedPaging(len(feeds), len(feeds) == pageSize)
	ctx.Data["Page"] = pager
	// publishing a revision also pushes its tag, the release entry already tells the story
	ctx.Data["Feeds"] = slices.DeleteFunc(feeds, func(a *activities_model.Action) bool {
		return a.OpType == activities_model.ActionPushTag && paper.IsPaperRevisionTag(a.GetTag())
	})

	if ctxUser.ID == ctx.Doer.ID {
		if err := prepareDashboardTodos(ctx); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	if err := prepareDashboardPapers(ctx, ctxUser); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.HTML(http.StatusOK, tplDashboard)
}

const dashboardListSize = 6

type dashboardTodo struct {
	Issue  *issues_model.Issue
	Review bool
}

// prepareDashboardTodos lists the open review requests and mentions waiting for the doer.
func prepareDashboardTodos(ctx *context.Context) error {
	accessible := builder.In("issue.repo_id", builder.Select("id").From("repository").Where(repo_model.AccessibleRepositoryCondition(ctx.Doer, unit.TypeInvalid)))
	find := func(opts issues_model.IssuesOptions) (issues_model.IssueList, error) {
		opts.Paginator = &db.ListOptions{PageSize: dashboardListSize}
		opts.RepoCond = accessible
		opts.IsClosed = optional.Some(false)
		opts.SortType = "recentupdate"
		return issues_model.Issues(ctx, &opts)
	}
	reviews, err := find(issues_model.IssuesOptions{ReviewRequestedID: ctx.Doer.ID, IsPull: optional.Some(true)})
	if err != nil {
		return err
	}
	mentions, err := find(issues_model.IssuesOptions{MentionedID: ctx.Doer.ID})
	if err != nil {
		return err
	}

	todos := make([]*dashboardTodo, 0, len(reviews)+len(mentions))
	seen := container.Set[int64]{}
	for _, issue := range reviews {
		seen.Add(issue.ID)
		todos = append(todos, &dashboardTodo{Issue: issue, Review: true})
	}
	for _, issue := range mentions {
		if seen.Add(issue.ID) {
			todos = append(todos, &dashboardTodo{Issue: issue})
		}
	}
	todos = todos[:min(len(todos), dashboardListSize)]
	issues := make(issues_model.IssueList, 0, len(todos))
	for _, todo := range todos {
		issues = append(issues, todo.Issue)
	}
	if _, err := issues.LoadRepositories(ctx); err != nil {
		return err
	}
	ctx.Data["DashboardTodos"] = todos
	return nil
}

// prepareDashboardPapers lists the papers the context user owns or co-authors, most recently updated first.
func prepareDashboardPapers(ctx *context.Context, ctxUser *user_model.User) error {
	repos, count, err := repo_model.SearchRepository(ctx, repo_model.SearchRepoOptions{
		ListOptions: db.ListOptions{PageSize: dashboardListSize},
		Actor:       ctx.Doer,
		OwnerID:     ctxUser.ID,
		Private:     true,
		Archived:    optional.Some(false),
		OrderBy:     db.SearchOrderByRecentUpdated,
	})
	if err != nil {
		return err
	}
	metas, err := paper_model.GetPaperMetadataByRepoIDs(ctx, repos.IDs())
	if err != nil {
		return err
	}
	ctx.Data["DashboardPapers"] = repos
	ctx.Data["DashboardPaperCount"] = count
	ctx.Data["PaperMetadataMap"] = metas
	return nil
}

// Pulls renders the user's pull request overview page
func Pulls(ctx *context.Context) {
	if unit.TypePullRequests.UnitGlobalDisabled() {
		log.Debug("Pull request overview page not available as it is globally disabled.")
		ctx.Status(http.StatusNotFound)
		return
	}

	ctx.Data["Title"] = ctx.Tr("pull_requests")
	ctx.Data["PageIsPulls"] = true
	buildIssueOverview(ctx, unit.TypePullRequests)
}

// Issues renders the user's issues overview page
func Issues(ctx *context.Context) {
	if unit.TypeIssues.UnitGlobalDisabled() {
		log.Debug("Issues overview page not available as it is globally disabled.")
		ctx.Status(http.StatusNotFound)
		return
	}

	ctx.Data["Title"] = ctx.Tr("issues")
	ctx.Data["PageIsIssues"] = true
	buildIssueOverview(ctx, unit.TypeIssues)
}

func buildIssueOverview(ctx *context.Context, unitType unit.Type) {
	// ----------------------------------------------------
	// Determine user; can be either user or organization.
	// Return with NotFound or ServerError if unsuccessful.
	// ----------------------------------------------------

	ctxUser := prepareDashboardContextUserOrgTeams(ctx)
	if ctx.Written() {
		return
	}

	// Default to recently updated, unlike repository issues list
	sortType := util.IfZero(ctx.FormString("sort"), "recentupdate")

	// --------------------------------------------------------------------------------
	// Distinguish User from Organization.
	// Org:
	// - Remember pre-determined viewType string for later. Will be posted to ctx.Data.
	//   Organization does not have view type and filter mode.
	// User:
	// - Use ctx.FormString("type") to determine filterMode.
	//  The type is set when clicking for example "assigned to me" on the overview page.
	// - Remember either this or a fallback. Will be posted to ctx.Data.
	// --------------------------------------------------------------------------------

	// TODO: distinguish during routing

	viewType := ctx.FormString("type")
	var filterMode int
	switch viewType {
	case "assigned":
		filterMode = issues_model.FilterModeAssign
	case "created_by":
		filterMode = issues_model.FilterModeCreate
	case "mentioned":
		filterMode = issues_model.FilterModeMention
	case "review_requested":
		filterMode = issues_model.FilterModeReviewRequested
	case "reviewed_by":
		filterMode = issues_model.FilterModeReviewed
	case "your_repositories":
		fallthrough
	default:
		filterMode = issues_model.FilterModeYourRepositories
		viewType = "your_repositories"
	}

	isPullList := unitType == unit.TypePullRequests
	opts := &issues_model.IssuesOptions{
		IsPull:     optional.Some(isPullList),
		SortType:   sortType,
		IsArchived: optional.Some(false),
		Doer:       ctx.Doer,
	}
	// --------------------------------------------------------------------------
	// Build opts (IssuesOptions), which contains filter information.
	// Will eventually be used to retrieve issues relevant for the overview page.
	// Note: Non-final states of opts are used in-between, namely for:
	//       - Keyword search
	//       - Count Issues by repo
	// --------------------------------------------------------------------------

	// Get repository IDs where User/Org/Team has access.
	if ctx.Org != nil && ctx.Org.Organization != nil {
		opts.Owner = ctx.Org.Organization.AsUser()
		opts.Team = ctx.Org.Team

		issue.PrepareFilterIssueLabels(ctx, 0, ctx.Org.Organization.AsUser())
		if ctx.Written() {
			return
		}
	}
	// Get filter by author id & assignee id
	// the existing "/posters" handlers doesn't work for this case, it is unable to list the related users correctly.
	// In the future, we need something like github: "author:user1" to accept usernames directly.
	posterUsername := ctx.FormString("poster")
	ctx.Data["FilterPosterUsername"] = posterUsername
	opts.PosterID = user.GetPossibleDoerUserIDByName(ctx, posterUsername)
	assigneeUsername := ctx.FormString("assignee")
	ctx.Data["FilterAssigneeUsername"] = assigneeUsername
	opts.AssigneeID = user.GetPossibleDoerUserIDByName(ctx, assigneeUsername)

	searchMode := ctx.FormString("search_mode")

	// Search all repositories which
	//
	// As user:
	// - Owns the repository.
	// - Have collaborator permissions in repository.
	//
	// As org:
	// - Owns the repository.
	//
	// As team:
	// - Team org's owns the repository.
	// - Team has read permission to repository.
	repoOpts := repo_model.SearchRepoOptions{
		Actor:       ctx.Doer,
		OwnerID:     ctxUser.ID,
		Private:     true,
		AllPublic:   false,
		AllLimited:  false,
		Collaborate: optional.None[bool](),
		UnitType:    unitType,
		Archived:    optional.Some(false),
	}
	if opts.Team != nil {
		repoOpts.TeamID = opts.Team.ID
	}
	accessibleRepos := container.Set[int64]{}
	{
		ids, _, err := repo_model.SearchRepositoryIDs(ctx, repoOpts)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		accessibleRepos.AddMultiple(ids...)
		opts.RepoIDs = ids
		if len(opts.RepoIDs) == 0 {
			// no repos found, don't let the indexer return all repos
			opts.RepoIDs = []int64{0}
		}
	}
	if ctx.Doer.ID == ctxUser.ID && filterMode != issues_model.FilterModeYourRepositories {
		// If the doer is the same as the context user, which means the doer is viewing his own dashboard,
		// it's not enough to show the repos that the doer owns or has been explicitly granted access to,
		// because the doer may create issues or be mentioned in any public repo.
		// So we need search issues in all public repos.
		opts.AllPublic = true
	}

	switch filterMode {
	case issues_model.FilterModeAll:
	case issues_model.FilterModeYourRepositories:
	case issues_model.FilterModeAssign:
		opts.AssigneeID = strconv.FormatInt(ctx.Doer.ID, 10)
	case issues_model.FilterModeCreate:
		opts.PosterID = strconv.FormatInt(ctx.Doer.ID, 10)
	case issues_model.FilterModeMention:
		opts.MentionedID = ctx.Doer.ID
	case issues_model.FilterModeReviewRequested:
		opts.ReviewRequestedID = ctx.Doer.ID
	case issues_model.FilterModeReviewed:
		opts.ReviewedID = ctx.Doer.ID
	}

	// keyword holds the search term entered into the search field.
	keyword := strings.Trim(ctx.FormString("q"), " ")
	ctx.Data["Keyword"] = keyword

	// Educated guess: Do or don't show closed issues.
	isShowClosed := ctx.FormString("state") == "closed"
	opts.IsClosed = optional.Some(isShowClosed)

	// Make sure page number is at least 1. Will be posted to ctx.Data.
	page := max(ctx.FormInt("page"), 1)
	opts.Paginator = &db.ListOptions{
		Page:     page,
		PageSize: setting.UI.IssuePagingNum,
	}

	// Get IDs for labels (a filter option for issues/pulls).
	// Required for IssuesOptions.
	selectedLabels := ctx.FormString("labels")
	if len(selectedLabels) > 0 && selectedLabels != "0" {
		var err error
		opts.LabelIDs, err = base.StringsToInt64s(strings.Split(selectedLabels, ","))
		if err != nil {
			ctx.Flash.Error(ctx.Tr("invalid_data", selectedLabels), true)
		}
	}

	// ------------------------------
	// Get issues as defined by opts.
	// ------------------------------

	// Slice of Issues that will be displayed on the overview page
	// USING FINAL STATE OF opts FOR A QUERY.
	var issues issues_model.IssueList
	{
		issueIDs, _, err := issue_indexer.SearchIssues(ctx, issue_indexer.ToSearchOptions(keyword, opts).Copy(
			func(o *issue_indexer.SearchOptions) {
				o.SearchMode = indexer.SearchModeType(searchMode)
			},
		))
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

	commitStatuses, lastStatus, err := pull_service.GetIssuesAllCommitStatus(ctx, ctx.Doer, issues)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	// -------------------------------
	// Fill stats to post to ctx.Data.
	// -------------------------------
	issueStats, err := getUserIssueStats(ctx, ctxUser, filterMode, issue_indexer.ToSearchOptions(keyword, opts).Copy(
		func(o *issue_indexer.SearchOptions) {
			o.SearchMode = indexer.SearchModeType(searchMode)
		},
	))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	// Will be posted to ctx.Data.
	var shownIssues int64
	if !isShowClosed {
		shownIssues = issueStats.OpenCount
	} else {
		shownIssues = issueStats.ClosedCount
	}

	ctx.Data["IsShowClosed"] = isShowClosed

	ctx.Data["IssueRefEndNames"], ctx.Data["IssueRefURLs"] = issue_service.GetRefEndNamesAndURLs(issues, ctx.FormString("RepoLink"))

	if err := issues.LoadAttributes(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Issues"] = issues

	approvalCounts, err := issues.GetApprovalCounts(ctx)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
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
	ctx.Data["CommitLastStatus"] = lastStatus
	ctx.Data["CommitStatuses"] = commitStatuses
	ctx.Data["IssueStats"] = issueStats
	ctx.Data["ViewType"] = viewType
	ctx.Data["SortType"] = sortType
	ctx.Data["IsShowClosed"] = isShowClosed
	ctx.Data["SearchModes"] = issue_indexer.SupportedSearchModes()
	ctx.Data["SelectedSearchMode"] = ctx.FormTrim("search_mode")

	if isShowClosed {
		ctx.Data["State"] = "closed"
	} else {
		ctx.Data["State"] = "open"
	}

	pager := context.NewPagerBuilder(ctx).TotalCount(shownIssues).PerPageLimit(setting.UI.IssuePagingNum).CurPage(page).Build()
	ctx.Data["Page"] = pager

	ctx.HTML(http.StatusOK, tplIssues)
}

// ShowSSHKeys output all the ssh keys of user by uid
func ShowSSHKeys(ctx *context.Context) {
	keys, err := db.Find[asymkey_model.PublicKey](ctx, asymkey_model.FindPublicKeyOptions{
		OwnerID: ctx.ContextUser.ID,
	})
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	var buf bytes.Buffer
	// "authorized_keys" file format: "#" followed by comment line per key
	buf.WriteString("# Gitea isn't a key server. The keys are exported as the user uploaded and might not have been fully verified.\n")
	for i := range keys {
		if keys[i].Type == asymkey_model.KeyTypePrincipal {
			continue // SSH principal keys are not for signing or authentication
		}
		buf.WriteString(keys[i].OmitEmail())
		buf.WriteString("\n")
	}
	ctx.PlainTextBytes(http.StatusOK, buf.Bytes())
}

// ShowGPGKeys output all the public GPG keys of user by uid
func ShowGPGKeys(ctx *context.Context) {
	keys, err := db.Find[asymkey_model.GPGKey](ctx, asymkey_model.FindGPGKeyOptions{
		ListOptions: db.ListOptionsAll,
		OwnerID:     ctx.ContextUser.ID,
	})
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	entities := make([]*openpgp.Entity, 0)
	failedEntitiesID := make([]string, 0)
	for _, k := range keys {
		e, err := asymkey_model.GPGKeyToEntity(ctx, k)
		if err != nil {
			if asymkey_model.IsErrGPGKeyImportNotExist(err) {
				failedEntitiesID = append(failedEntitiesID, k.KeyID)
				continue // Skip previous import without backup of imported armored key
			}
			ctx.ServerErrorAuto(err)
			return
		}
		entities = append(entities, e)
	}
	var buf bytes.Buffer

	headers := make(map[string]string)
	// https://www.rfc-editor.org/rfc/rfc4880
	headers["Comment"] = "Gitea isn't a key server. The keys are exported as the user uploaded and might not have been fully verified."
	if len(failedEntitiesID) > 0 { // If some key need re-import to be exported
		headers["Note"] = "The keys with the following IDs couldn't be exported and need to be reuploaded " + strings.Join(failedEntitiesID, ", ")
	} else if len(entities) == 0 {
		headers["Note"] = "This user hasn't uploaded any GPG keys."
	}
	writer, _ := armor.Encode(&buf, "PGP PUBLIC KEY BLOCK", headers)
	for _, e := range entities {
		err = e.Serialize(writer) // TODO find why key are exported with a different cipherTypeByte as original (should not be blocking but strange)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	writer.Close()
	ctx.PlainTextBytes(http.StatusOK, buf.Bytes())
}

// UsernamePreRoute rewrites the route path if the username has a suffix, so that the correct handler can be called.
func UsernamePreRoute(next http.Handler) http.Handler {
	// HINT: OWNER-NAME-RESERVED-EXT: use the reserved extensions to check and rewrite requests
	suffixes := container.SetOf(".png", ".keys", ".gpg", feed.ExtNameRss, feed.ExtNameAtom)
	rewriteRoutePath := func(rctx *chi.Context, r *http.Request) (ownerPath, rewrittenExt string) {
		if rctx.RouteMethod != "HEAD" && rctx.RouteMethod != "GET" {
			return "", ""
		}
		// if there is no slash in the path, then it is possible to be a username or a username with a suffix
		possibleUsernameWithSuffix := rctx.RoutePath != "" && strings.IndexByte(rctx.RoutePath[1:], '/') == -1
		if !possibleUsernameWithSuffix {
			return "", ""
		}

		// HINT: USERNAME-AVATAR-APPLE-TOUCH-ICON: skip rewriting the path if it is an apple touch icon request
		isAppleTouchIcon := rctx.RoutePath == "/apple-touch-icon.png" || rctx.RoutePath == "/apple-touch-icon-precomposed.png"
		if isAppleTouchIcon {
			return "", ""
		}

		// try to extract the suffix from the path, if it is a valid suffix, then rewrite the path to "/-/ownername.png/{username}"
		ext := path.Ext(rctx.RoutePath)
		if suffixes.Contains(ext) {
			return rctx.RoutePath[:len(rctx.RoutePath)-len(ext)], ext
		}
		// also try to rewrite "/username" to "/-/ownername.rss/{username}" if the Accept header is for RSS or Atom
		if strings.Contains(r.Header.Get("Accept"), feed.ContentTypeRssXml) {
			return rctx.RoutePath, feed.ExtNameRss
		} else if strings.Contains(r.Header.Get("Accept"), feed.ContentTypeAtomXml) {
			return rctx.RoutePath, feed.ExtNameAtom
		}
		return "", ""
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rctx := chi.RouteContext(r.Context())
		if ownerPath, rewrittenExt := rewriteRoutePath(rctx, r); ownerPath != "/" && rewrittenExt != "" {
			// Owner path can be something like "/" (site home) or "/explore" (endpoint of reserved username)
			// It's safe to pass the owner path to the handler as is and just let the handler respond 4xx.
			// Because the server doesn't respond avatar, keys or feeds for these endpoints.
			rctx.RoutePath = "/-/ownername" + rewrittenExt + ownerPath
		}
		next.ServeHTTP(w, r)
	})
}

func getUserIssueStats(ctx *context.Context, ctxUser *user_model.User, filterMode int, opts *issue_indexer.SearchOptions) (ret *issues_model.IssueStats, err error) {
	ret = &issues_model.IssueStats{}
	doerID := ctx.Doer.ID

	opts = opts.Copy(func(o *issue_indexer.SearchOptions) {
		// If the doer is the same as the context user, which means the doer is viewing his own dashboard,
		// it's not enough to show the repos that the doer owns or has been explicitly granted access to,
		// because the doer may create issues or be mentioned in any public repo.
		// So we need search issues in all public repos.
		o.AllPublic = doerID == ctxUser.ID
	})

	// Open/Closed are for the tabs of the issue list
	{
		openClosedOpts := opts.Copy()
		switch filterMode {
		case issues_model.FilterModeAll:
			// no-op
		case issues_model.FilterModeYourRepositories:
			openClosedOpts.AllPublic = false
		case issues_model.FilterModeAssign:
			openClosedOpts.AssigneeID = strconv.FormatInt(doerID, 10)
		case issues_model.FilterModeCreate:
			openClosedOpts.PosterID = strconv.FormatInt(doerID, 10)
		case issues_model.FilterModeMention:
			openClosedOpts.MentionID = optional.Some(doerID)
		case issues_model.FilterModeReviewRequested:
			openClosedOpts.ReviewRequestedID = optional.Some(doerID)
		case issues_model.FilterModeReviewed:
			openClosedOpts.ReviewedID = optional.Some(doerID)
		}
		openClosedOpts.IsClosed = optional.Some(false)
		ret.OpenCount, err = issue_indexer.CountIssues(ctx, openClosedOpts)
		if err != nil {
			return nil, err
		}
		openClosedOpts.IsClosed = optional.Some(true)
		ret.ClosedCount, err = issue_indexer.CountIssues(ctx, openClosedOpts)
		if err != nil {
			return nil, err
		}
	}

	// Below stats are for the left sidebar
	opts = opts.Copy(func(o *issue_indexer.SearchOptions) {
		o.AssigneeID = ""
		o.PosterID = ""
		o.MentionID = nil
		o.ReviewRequestedID = nil
		o.ReviewedID = nil
	})

	ret.YourRepositoriesCount, err = issue_indexer.CountIssues(ctx, opts.Copy(func(o *issue_indexer.SearchOptions) { o.AllPublic = false }))
	if err != nil {
		return nil, err
	}
	ret.AssignCount, err = issue_indexer.CountIssues(ctx, opts.Copy(func(o *issue_indexer.SearchOptions) { o.AssigneeID = strconv.FormatInt(doerID, 10) }))
	if err != nil {
		return nil, err
	}
	ret.CreateCount, err = issue_indexer.CountIssues(ctx, opts.Copy(func(o *issue_indexer.SearchOptions) { o.PosterID = strconv.FormatInt(doerID, 10) }))
	if err != nil {
		return nil, err
	}
	ret.MentionCount, err = issue_indexer.CountIssues(ctx, opts.Copy(func(o *issue_indexer.SearchOptions) { o.MentionID = optional.Some(doerID) }))
	if err != nil {
		return nil, err
	}
	if !opts.IsPull.Value() {
		return ret, nil
	}
	ret.ReviewRequestedCount, err = issue_indexer.CountIssues(ctx, opts.Copy(func(o *issue_indexer.SearchOptions) { o.ReviewRequestedID = optional.Some(doerID) }))
	if err != nil {
		return nil, err
	}
	ret.ReviewedCount, err = issue_indexer.CountIssues(ctx, opts.Copy(func(o *issue_indexer.SearchOptions) { o.ReviewedID = optional.Some(doerID) }))
	if err != nil {
		return nil, err
	}
	return ret, nil
}
