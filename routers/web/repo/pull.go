// Copyright 2018 The Gitea Authors.
// Copyright 2014 The Gogs Authors.
// All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	pull_model "github.com/AI4Tuffy/ourfruit/models/pull"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/emoji"
	"github.com/AI4Tuffy/ourfruit/modules/fileicon"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
	"github.com/AI4Tuffy/ourfruit/modules/glob"
	issue_template "github.com/AI4Tuffy/ourfruit/modules/issue/template"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	shared_user "github.com/AI4Tuffy/ourfruit/routers/web/shared/user"
	asymkey_service "github.com/AI4Tuffy/ourfruit/services/asymkey"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/context/upload"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	git_service "github.com/AI4Tuffy/ourfruit/services/git"
	"github.com/AI4Tuffy/ourfruit/services/gitdiff"
	"github.com/AI4Tuffy/ourfruit/services/notifications"
	pull_service "github.com/AI4Tuffy/ourfruit/services/pull"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
	user_service "github.com/AI4Tuffy/ourfruit/services/user"
)

const (
	tplPullCommits templates.TplName = "repo/pulls/commits"
	tplPullFiles   templates.TplName = "repo/pulls/files"

	pullRequestTemplateKey = "PullRequestTemplate"
)

var pullRequestTemplateCandidates = []string{
	"PULL_REQUEST_TEMPLATE.md",
	"PULL_REQUEST_TEMPLATE.yaml",
	"PULL_REQUEST_TEMPLATE.yml",
	"pull_request_template.md",
	"pull_request_template.yaml",
	"pull_request_template.yml",
	".gitea/PULL_REQUEST_TEMPLATE.md",
	".gitea/PULL_REQUEST_TEMPLATE.yaml",
	".gitea/PULL_REQUEST_TEMPLATE.yml",
	".gitea/pull_request_template.md",
	".gitea/pull_request_template.yaml",
	".gitea/pull_request_template.yml",
	".github/PULL_REQUEST_TEMPLATE.md",
	".github/PULL_REQUEST_TEMPLATE.yaml",
	".github/PULL_REQUEST_TEMPLATE.yml",
	".github/pull_request_template.md",
	".github/pull_request_template.yaml",
	".github/pull_request_template.yml",
}

func getPullInfo(ctx *context.Context) (issue *issues_model.Issue, ok bool) {
	issue, err := issues_model.GetIssueByIndex(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("index"))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return nil, false
	}
	if err = issue.LoadPoster(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return nil, false
	}
	if err := issue.LoadRepo(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return nil, false
	}
	ctx.Data["Title"] = fmt.Sprintf("#%d - %s", issue.Index, emoji.ReplaceAliases(issue.DisplayTitle()))
	ctx.Data["Issue"] = issue

	if !issue.IsPull {
		ctx.Redirect(issue.Link())
		return nil, false
	}

	if err = issue.LoadPullRequest(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return nil, false
	}

	if err = issue.PullRequest.LoadHeadRepo(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return nil, false
	}

	if ctx.IsSigned {
		// Update issue-user.
		if err := notifications.SetIssueReadBy(ctx, issue.ID, ctx.Doer.ID); err != nil {
			ctx.ServerErrorAuto(err)
			return nil, false
		}
	}

	return issue, true
}

// GetPullDiffStats get Pull Requests diff stats
func GetPullDiffStats(ctx *context.Context) {
	// FIXME: this getPullInfo seems to be a duplicate call with other route handlers
	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	pull := issue.PullRequest

	mergeBaseCommitID := GetMergedBaseCommitID(ctx, issue)
	if mergeBaseCommitID == "" {
		return // no merge base, do nothing, do not stop the route handler, see below
	}

	// do not report 500 server error to end users if error occurs, otherwise a PR missing ref won't be able to view.
	headCommitID, err := ctx.Repo.GitRepo.GetRefCommitID(ctx, pull.GetGitHeadRefName())
	if errors.Is(err, util.ErrNotExist) {
		return
	} else if err != nil {
		log.Error("Failed to GetRefCommitID: %v, repo: %v", err, ctx.Repo.Repository.FullName())
		return
	}
	diffShortStat, err := gitdiff.GetDiffShortStat(ctx, ctx.Repo.GitRepo, &gitdiff.DiffCommonOptions{BeforeCommitID: mergeBaseCommitID, AfterCommitID: headCommitID})
	if err != nil {
		log.Error("Failed to GetDiffShortStat: %v, repo: %v", err, ctx.Repo.Repository.FullName())
		return
	}

	ctx.Data["DiffShortStat"] = diffShortStat
}

func GetMergedBaseCommitID(ctx *context.Context, issue *issues_model.Issue) string {
	pull := issue.PullRequest

	var baseCommit string
	// Some migrated PR won't have any Base SHA and lose history, try to get one
	if pull.MergeBase == "" {
		var commitSHA, parentCommit string
		// If there is a head or a patch file, and it is readable, grab info
		commitSHA, err := ctx.Repo.GitRepo.GetRefCommitID(ctx, pull.GetGitHeadRefName())
		if err != nil {
			// Head File does not exist, try the patch
			commitSHA, err = ctx.Repo.GitRepo.ReadPatchCommit(pull.Index)
			if err == nil {
				// Recreate pull head in files for next time
				if err := git.UpdateRef(ctx, ctx.Repo.Repository, pull.GetGitHeadRefName(), commitSHA); err != nil {
					log.Error("Could not write head file", err)
				}
			} else {
				// There is no history available
				log.Trace("No history file available for PR %d", pull.Index)
			}
		}
		if commitSHA != "" {
			// Get immediate parent of the first commit in the patch, grab history back
			parentCommit, _, err = gitcmd.NewCommand("rev-list", "-1", "--skip=1").
				AddDynamicArguments(commitSHA).WithRepo(ctx.Repo.Repository).RunStdString(ctx)
			if err == nil {
				parentCommit = strings.TrimSpace(parentCommit)
			}
			// Special case on Git < 2.25 that doesn't fail on immediate empty history
			if err != nil || parentCommit == "" {
				log.Info("No known parent commit for PR %d, error: %v", pull.Index, err)
				// bring at least partial history if it can work
				parentCommit = commitSHA
			}
		}
		baseCommit = parentCommit
	} else {
		// Keep an empty history or original commit
		baseCommit = pull.MergeBase
	}

	return baseCommit
}

type pullMergeBoxData struct {
	ReloadingInterval int
	StatusCheckData   *pullCommitStatusCheckData

	hasOverridableBlockers bool
	canBypassProtection    bool
	hasPermToMerge         bool
	mergeSigningError      error
	mergeBlockers          []template.HTML

	ShowUpdatePullInfo   bool
	UpdateURL            string
	MergeForm            *pullMergeForm
	CanCompareManuscript bool

	ReviewSection         *pullMergeBoxSection
	MergeSection          *pullMergeBoxSection
	BlockedSection        *pullMergeBoxSection
	WorkInProgressSection *pullMergeBoxSection
}

func (d *pullMergeBoxData) addOverridableBlocker(info template.HTML) {
	d.hasOverridableBlockers = true
	d.mergeBlockers = append(d.mergeBlockers, info)
}

// pullRequestViewInfo is a structured type for viewing pull request
// Refactoring plan:
// * move dynamic template-data-based variable into this struct
// * let backend handle complex logic, prepare everything, avoid plenty of "if" blocks in tmpl
type pullRequestViewInfo struct {
	issue *issues_model.Issue

	IsPullRequestBroken bool
	HeadBranchCommitID  string

	CompareInfo         git_service.CompareInfo
	ProtectedBranchRule *git_model.ProtectedBranch
	MergeBoxData        *pullMergeBoxData

	workInProgressPrefix string
}

func newPullRequestViewInfo() *pullRequestViewInfo {
	return &pullRequestViewInfo{}
}

func (prInfo *pullRequestViewInfo) prepareViewInfo(ctx *context.Context, issue *issues_model.Issue) {
	prInfo.issue = issue
	ctx.Data["PullRequestWorkInProgressPrefixes"] = setting.Repository.PullRequest.WorkInProgressPrefixes

	if err := issue.PullRequest.LoadHeadRepo(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if err := issue.PullRequest.LoadBaseRepo(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if issue.PullRequest.HasMerged {
		prInfo.prepareViewMergedPullInfo(ctx)
	} else {
		prInfo.prepareViewOpenPullInfo(ctx)
	}
}

// PreparePullPreviewInfo loads a pull request's head and base commit IDs for manuscript preview.
func PreparePullPreviewInfo(ctx *context.Context) (*issues_model.Issue, string, string, bool) {
	issue, ok := getPullInfo(ctx)
	if !ok {
		return nil, "", "", false
	}
	prViewInfo := newPullRequestViewInfo()
	prViewInfo.prepareViewInfo(ctx, issue)
	if ctx.Written() {
		return nil, "", "", false
	}
	headCommitID := prViewInfo.CompareInfo.HeadCommitID
	if headCommitID == "" && issue.PullRequest.HasMerged {
		headCommitID = issue.PullRequest.MergedCommitID
	}
	baseCommitID := util.IfZero(prViewInfo.CompareInfo.CompareBase, GetMergedBaseCommitID(ctx, issue))
	return issue, headCommitID, baseCommitID, true
}

func (prInfo *pullRequestViewInfo) prepareViewFillInfo(ctx *context.Context, baseRef git.RefName) {
	prInfo.prepareViewFillCompareInfo(ctx, baseRef)
	if ctx.Written() {
		return
	}
}

func (prInfo *pullRequestViewInfo) prepareViewFillCompareInfo(ctx *context.Context, baseRef git.RefName) {
	var err error
	pull := prInfo.issue.PullRequest
	prInfo.CompareInfo, err = git_service.GetCompareInfo(ctx, git_service.CompareBaseHead{
		BaseRepo:    ctx.Repo.Repository,
		BaseGitRepo: ctx.Repo.GitRepo,
		BaseRef:     baseRef,
		HeadRepo:    ctx.Repo.Repository,
		HeadGitRepo: ctx.Repo.GitRepo,
		HeadRef:     git.RefName(pull.GetGitHeadRefName()),
	}, false, false)
	if err != nil {
		if !errors.Is(err, util.ErrNotExist) && !gitcmd.IsStderr(err, gitcmd.StderrNotValidObjectName) {
			log.Error("GetCompareInfo: %v", err)
		}
		prInfo.IsPullRequestBroken = true
	}

	prInfo.HeadBranchCommitID, err = getViewPullHeadBranchCommitID(ctx, pull)
	if err != nil {
		if !errors.Is(err, util.ErrNotExist) {
			log.Error("GetViewPullHeadBranchCommitID: %v", err)
		}
		prInfo.IsPullRequestBroken = true
	}
	if !pull.Issue.IsClosed && (prInfo.HeadBranchCommitID != prInfo.CompareInfo.HeadCommitID) {
		// if the PR is still open, but its "branch commit in head repo"
		// doesn't match "the PR's internal git ref commit in base repo", then the PR is broken
		prInfo.IsPullRequestBroken = true
	}

	ctx.Data["NumCommits"] = len(prInfo.CompareInfo.Commits)
	ctx.Data["NumFiles"] = prInfo.CompareInfo.NumFiles
}

func (prInfo *pullRequestViewInfo) prepareMergeBoxStatusCheckData(ctx *context.Context) {
	headCommitID := prInfo.CompareInfo.HeadCommitID
	if headCommitID == "" {
		return
	}

	data := prInfo.MergeBoxData

	var pbRequiredContexts []string
	enableStatusCheck := prInfo.ProtectedBranchRule != nil && prInfo.ProtectedBranchRule.EnableStatusCheck
	if prInfo.ProtectedBranchRule != nil {
		pbRequiredContexts = prInfo.ProtectedBranchRule.StatusCheckContexts
	}

	commitStatuses, err := pull_service.GetLatestPullCommitStatuses(ctx, ctx.Repo.Repository.ID, prInfo.CompareInfo.HeadCommitID)
	if err != nil {
		log.Error("GetLatestPullCommitStatuses: %v", err)
	}

	// Effective required contexts = branch-protection contexts + required scoped workflow checks.
	requiredContexts := pbRequiredContexts
	if effective, err := pull_service.EffectiveRequiredContexts(ctx, ctx.Repo.Repository, prInfo.ProtectedBranchRule); err != nil {
		log.Error("EffectiveRequiredContexts: %v", err)
	} else {
		requiredContexts = effective
	}

	git_model.CommitStatusesApplyDoerPermission(ctx, ctx.Doer, commitStatuses)

	// Required scoped workflow checks gate the merge even when the branch protection's own status check is disabled
	if (enableStatusCheck || len(requiredContexts) > 0) && !pull_service.MergeRequiredContextsCommitStatus(commitStatuses, requiredContexts).IsSuccess() {
		data.hasOverridableBlockers = true
	}
	if len(commitStatuses) == 0 && len(requiredContexts) == 0 {
		if enableStatusCheck { // without a checks section, this is the only place showing why merging is blocked
			data.addOverridableBlocker(ctx.Locale.Tr("repo.pulls.status_checks_waiting"))
		}
		return
	}

	statusCheckData := &pullCommitStatusCheckData{}
	data.StatusCheckData = statusCheckData
	statusCheckData.groupStatuses(commitStatuses, requiredContexts, ctx.Locale)
}

// prepareViewMergedPullInfo show meta information for a merged pull request view page
func (prInfo *pullRequestViewInfo) prepareViewMergedPullInfo(ctx *context.Context) {
	ctx.Data["HasMerged"] = true
	baseCommit := GetMergedBaseCommitID(ctx, prInfo.issue)
	prInfo.prepareViewFillInfo(ctx, git.RefName(baseCommit))
}

type pullCommitStatusCheckData struct {
	StatusCheckGroups []*statusCheckGroup
	counts            map[statusCheckKind]int
}

func getViewPullHeadBranchCommitID(ctx *context.Context, pull *issues_model.PullRequest) (string, error) {
	switch pull.Flow {
	case issues_model.PullRequestFlowGithub:
		if pull.HeadRepo == nil {
			return "", util.ErrNotExist
		}
		headGitRepo, err := git.RepositoryFromRequestContextOrOpen(ctx, pull.HeadRepo)
		if err != nil {
			return "", err
		}
		return headGitRepo.GetRefCommitID(ctx, git.RefNameFromBranch(pull.HeadBranch).String())
	case issues_model.PullRequestFlowAGit:
		baseGitRepo, err := git.RepositoryFromRequestContextOrOpen(ctx, pull.BaseRepo)
		if err != nil {
			return "", err
		}
		return baseGitRepo.GetRefCommitID(ctx, pull.GetGitHeadRefName())
	}
	setting.PanicInDevOrTesting("invalid pull request flow type: %v", pull.Flow)
	return "", util.ErrNotExist
}

func (prInfo *pullRequestViewInfo) prepareViewOpenPullInfo(ctx *context.Context) {
	pull := prInfo.issue.PullRequest
	if exist, _ := git_model.IsBranchExist(ctx, pull.BaseRepo.ID, pull.BaseBranch); !exist {
		// if base branch doesn't exist, prepare from the merge base
		prInfo.prepareViewFillInfo(ctx, git.RefName(pull.MergeBase))
		return
	}

	prInfo.prepareViewFillInfo(ctx, git.RefNameFromBranch(pull.BaseBranch))
	if ctx.Written() {
		return
	}

	ctx.Data["PullHeadCommitID"] = prInfo.CompareInfo.HeadCommitID

	if prInfo.CompareInfo.HeadCommitID == prInfo.CompareInfo.CompareBase {
		ctx.Data["IsNothingToCompare"] = true
	}

	// this one is used by: title edit, sidebar toggle, and merge-box toggle
	prInfo.workInProgressPrefix = pull.GetWorkInProgressPrefix(ctx)
	if pull.IsWorkInProgress(ctx) {
		ctx.Data["IsPullWorkInProgress"] = prInfo.workInProgressPrefix != ""
		ctx.Data["WorkInProgressPrefix"] = prInfo.workInProgressPrefix
	}
}

func createRequiredContextMatcher(requiredContext string) func(string) bool {
	if gp, err := glob.Compile(requiredContext); err == nil {
		return func(contextToCheck string) bool {
			return gp.Match(contextToCheck)
		}
	}

	// Legacy status-check contexts can contain invalid glob expressions.
	return func(contextToCheck string) bool {
		return requiredContext == contextToCheck
	}
}

type pullCommitList struct {
	Commits             []pull_service.CommitInfo `json:"commits"`
	LastReviewCommitSha string                    `json:"last_review_commit_sha"`
	Locale              map[string]any            `json:"locale"`
}

// GetPullCommits get all commits for given pull request
func GetPullCommits(ctx *context.Context) {
	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	resp := &pullCommitList{}

	commits, lastReviewCommitSha, err := pull_service.GetPullCommits(ctx, ctx.Repo.GitRepo, ctx.Doer, issue, ctx.Locale.TrString("repo.pulls.update_branch_success"))
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, err)
		return
	}

	// Get the needed locale
	resp.Locale = map[string]any{
		"lang":                                ctx.Locale.Language(),
		"show_all_commits":                    ctx.Tr("repo.pulls.show_all_commits"),
		"show_changes_since_your_last_review": ctx.Tr("repo.pulls.show_changes_since_your_last_review"),
		"select_commit_hold_shift_for_range":  ctx.Tr("repo.pulls.select_commit_hold_shift_for_range"),
	}

	resp.Commits = commits
	resp.LastReviewCommitSha = lastReviewCommitSha

	ctx.JSON(http.StatusOK, resp)
}

// ViewPullCommits show commits for a pull request
func ViewPullCommits(ctx *context.Context) {
	ctx.Data["PageIsPullList"] = true
	ctx.Data["PageIsPullCommits"] = true

	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	prViewInfo := newPullRequestViewInfo()
	prViewInfo.prepareViewInfo(ctx, issue)
	if ctx.Written() {
		return
	}
	prCompareInfo := &prViewInfo.CompareInfo
	if prCompareInfo.HeadCommitID == "" {
		ctx.NotFound()
		return
	}

	commits, err := processGitCommits(ctx, prCompareInfo.Commits)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Commits"] = commits
	ctx.Data["CommitCount"] = len(commits)

	ctx.Data["HasIssuesOrPullsWritePermission"] = ctx.Repo.Permission.CanWriteIssuesOrPulls(issue.IsPull)
	ctx.Data["IsIssuePoster"] = ctx.IsSigned && issue.IsPoster(ctx.Doer.ID)

	// For PR commits page
	PrepareBranchList(ctx)
	if ctx.Written() {
		return
	}
	ctx.HTML(http.StatusOK, tplPullCommits)
}

func indexCommit(commits []*git.Commit, commitID string) *git.Commit {
	for i := range commits {
		if commits[i].ID.String() == commitID {
			return commits[i]
		}
	}
	return nil
}

// setSingleCommitNavContext exposes the reviewed commit and its neighbors.
func setSingleCommitNavContext(ctx *context.Context, commits []*git.Commit, commit *git.Commit) {
	idx := slices.IndexFunc(commits, func(c *git.Commit) bool { return bytes.Equal(c.ID.RawValue(), commit.ID.RawValue()) })
	if idx < 0 {
		return
	}

	ctx.Data["SingleCommit"] = commit
	ctx.Data["SingleCommitIndex"] = len(commits) - idx
	ctx.Data["SingleCommitCount"] = len(commits)

	// The commit list is newest-first while a reviewer walks it oldest-first, so the indexes are mirrored.
	if idx+1 < len(commits) {
		ctx.Data["SingleCommitPrevID"] = commits[idx+1].ID.String()
	}
	if idx > 0 {
		ctx.Data["SingleCommitNextID"] = commits[idx-1].ID.String()
	}
}

func PreparePullReviewForm(ctx *context.Context, issue *issues_model.Issue, commitID string) error {
	ctx.Data["ReviewCommitID"] = commitID
	upload.AddUploadContext(ctx, "comment")
	if !ctx.IsSigned {
		return nil
	}

	var pending int64
	review, err := issues_model.GetCurrentReview(ctx, ctx.Doer, issue)
	if err != nil && !issues_model.IsErrReviewNotExist(err) {
		return err
	}
	if review != nil {
		pending, err = issues_model.CountComments(ctx, &issues_model.FindCommentsOptions{
			Type:     issues_model.CommentTypeCode,
			ReviewID: review.ID,
			IssueID:  issue.ID,
		})
		if err != nil {
			return err
		}
	}
	ctx.Data["CurrentReview"] = review
	ctx.Data["PendingCodeCommentNumber"] = pending
	return nil
}

// ViewPullFiles render pull request changed files list page
func viewPullFiles(ctx *context.Context, beforeCommitID, afterCommitID string) {
	var err error

	ctx.Data["PageIsPullList"] = true
	ctx.Data["PageIsPullFiles"] = true

	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	pull := issue.PullRequest

	gitRepo := ctx.Repo.GitRepo

	prViewInfo := newPullRequestViewInfo()
	prViewInfo.prepareViewInfo(ctx, issue)
	if ctx.Written() {
		return
	}
	prCompareInfo := &prViewInfo.CompareInfo
	if prCompareInfo.HeadCommitID == "" {
		ctx.NotFound()
		return
	}

	headCommitID := prCompareInfo.HeadCommitID
	// show all commits when:
	// * both before and after commit IDs are empty (default view)
	// * before commit ID is the PR's base commit and after commit ID is the PR's head commit (default view)
	// * there is only one commit in the PR and after commit ID is the PR's head commit (single-commit view)
	isShowAllCommits := (beforeCommitID == "" && afterCommitID == "") ||
		(beforeCommitID == prCompareInfo.CompareBase && afterCommitID == headCommitID) ||
		(beforeCommitID == "" && afterCommitID == headCommitID && len(prCompareInfo.Commits) == 1)
	isSingleCommit := beforeCommitID == "" && afterCommitID != "" && !isShowAllCommits

	// it's questionable why single commit review can be submitted, but the range commits review cannot be submitted
	ctx.Data["CanSubmitReview"] = isShowAllCommits || isSingleCommit
	ctx.Data["IsShowingAllCommits"] = isShowAllCommits

	// "commits list" is half-open, half-closed: (base, head]
	// * base commit is not in the list
	// * if the PR is empty, the list is also empty (head commit is not in the list)

	afterCommitID = util.IfZero(afterCommitID, headCommitID)
	afterCommit := indexCommit(prCompareInfo.Commits, afterCommitID)
	if afterCommit == nil && afterCommitID == headCommitID {
		afterCommit, err = gitRepo.GetCommit(ctx, afterCommitID)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}
	if afterCommit == nil && isSingleCommit {
		ctx.Flash.Info(ctx.Tr("repo.paper.earlier_edit_unavailable"))
		ctx.Redirect(issue.Link() + "/files")
		return
	}
	if afterCommit == nil {
		ctx.NotFound()
		return
	}

	var beforeCommit *git.Commit
	if isSingleCommit {
		beforeCommit, err = afterCommit.Parent(ctx, ctx.Repo.GitRepo, 0)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		beforeCommitID = beforeCommit.ID.String()
	} else {
		beforeCommitID = util.IfZero(beforeCommitID, prCompareInfo.CompareBase)
		beforeCommit = indexCommit(prCompareInfo.Commits, beforeCommitID)
		if beforeCommit == nil && beforeCommitID == prCompareInfo.CompareBase {
			// base commit is not in the list of the pull request commits
			beforeCommit, err = gitRepo.GetCommit(ctx, beforeCommitID)
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
		}
	}
	if beforeCommit == nil {
		ctx.NotFound()
		return
	}

	ctx.Data["CompareInfo"] = prCompareInfo
	ctx.Data["AfterCommitID"] = afterCommitID
	ctx.Data["BeforeCommitID"] = beforeCommitID

	if isSingleCommit {
		setSingleCommitNavContext(ctx, prCompareInfo.Commits, afterCommit)
	}

	maxLines, maxFiles := setting.Git.MaxGitDiffLines, setting.Git.MaxGitDiffFiles
	files := ctx.FormStrings("files")
	fileOnly := ctx.FormBool("file-only")
	if fileOnly && (len(files) == 2 || len(files) == 1) {
		maxLines, maxFiles = -1, -1
	}

	diffCommonOptions := gitdiff.DiffCommonOptions{
		BeforeCommitID:     beforeCommitID,
		AfterCommitID:      afterCommitID,
		WhitespaceBehavior: gitdiff.GetWhitespaceFlag(GetWhitespaceBehavior(ctx)),
	}
	diffOptions := &gitdiff.DiffOptions{
		DiffCommonOptions: diffCommonOptions,
		SkipTo:            ctx.FormString("skip-to"),
		MaxLines:          maxLines,
		MaxLineCharacters: setting.Git.MaxGitDiffLineCharacters,
		MaxFiles:          maxFiles,
	}

	diff, err := gitdiff.GetDiffForRender(ctx, ctx.Repo.RepoLink, gitRepo, diffOptions, files...)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	// if we're not logged in or only a single commit (or commit range) is shown we
	// have to load only the diff and not get the viewed information
	// as the viewed information is designed to be loaded only on latest PR
	// diff and if you're signed in.
	var reviewState *pull_model.ReviewState
	var numViewedFiles int
	if ctx.IsSigned && isShowAllCommits {
		reviewState, err = gitdiff.SyncUserSpecificDiff(ctx, ctx.Doer.ID, pull, gitRepo, diff, diffOptions)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		if reviewState != nil {
			numViewedFiles = reviewState.GetViewedFileCount()
		}
	}

	diffShortStat, err := gitdiff.GetDiffShortStat(ctx, ctx.Repo.GitRepo, &diffCommonOptions)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["DiffShortStat"] = diffShortStat
	ctx.Data["NumViewedFiles"] = numViewedFiles

	ctx.PageData["prReview"] = map[string]any{
		"numberOfFiles":       diffShortStat.NumFiles,
		"numberOfViewedFiles": numViewedFiles,
	}

	if err = diff.LoadComments(ctx, issue, ctx.Doer, GetShowOutdatedComments(ctx)); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	allComments := issues_model.CommentList{}
	for _, file := range diff.Files {
		for _, section := range file.Sections {
			for _, line := range section.Lines {
				allComments = append(allComments, line.Comments...)
				if line.SectionInfo != nil {
					for _, commented := range line.SectionInfo.CommentedLines {
						allComments = append(allComments, commented.Comments...)
					}
				}
			}
		}
	}
	if err = preparePaperChanges(ctx, diff, beforeCommitID, afterCommitID); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if err := allComments.LoadAttachments(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	pb := prViewInfo.ProtectedBranchRule
	if prViewInfo.ProtectedBranchRule != nil {
		protectedFilePatterns := pb.GetProtectedFilePatterns()
		if len(protectedFilePatterns) != 0 {
			for _, file := range diff.Files {
				// when a file is renamed, we need to check both the old and new names against the protected file patterns
				file.IsProtected = pb.IsProtectedFile(protectedFilePatterns, file.OldName) || pb.IsProtectedFile(protectedFilePatterns, file.Name)
			}
		}
	}

	if !fileOnly {
		// note: use mergeBase is set to false because we already have the merge base from the pull request info
		diffTree, err := gitdiff.GetDiffTree(ctx, gitRepo, false, beforeCommitID, afterCommitID)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		var filesViewedState map[string]pull_model.ViewedState
		if reviewState != nil {
			filesViewedState = reviewState.UpdatedFiles
		}

		ctx.PageData["DiffFileTree"] = transformDiffTreeForWeb(diffTree, filesViewedState)
		ctx.PageData["FolderIcon"] = fileicon.RenderEntryIconHTML(fileicon.EntryInfoFolder())
		ctx.PageData["FolderOpenIcon"] = fileicon.RenderEntryIconHTML(fileicon.EntryInfoFolderOpen())
	}

	ctx.Data["Diff"] = diff
	ctx.Data["DiffBlobExcerptData"] = &gitdiff.DiffBlobExcerptData{
		BaseLink:       ctx.Repo.RepoLink + "/blob_excerpt",
		PullIssueIndex: pull.Index,
		DiffStyle:      GetDiffViewStyle(ctx),
		AfterCommitID:  afterCommitID,
	}
	ctx.Data["DiffNotAvailable"] = diffShortStat.NumFiles == 0
	ctx.Data["ShowDiffSummaryInToolbar"] = diffShortStat.NumFiles != 0

	if ctx.Data["CanMarkConversation"], err = issues_model.CanMarkConversation(ctx, issue, ctx.Doer); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	setCompareContext(ctx, beforeCommit, afterCommit, ctx.Repo.Owner.Name, ctx.Repo.Repository.Name)

	assigneeUsers, err := repo_model.GetRepoAssignees(ctx, ctx.Repo.Repository)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	ctx.Data["Assignees"] = shared_user.MakeSelfOnTop(ctx.Doer, assigneeUsers)

	// Review the latest commit in the selected range.
	if err = PreparePullReviewForm(ctx, issue, afterCommitID); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.Data["IsIssuePoster"] = ctx.Doer != nil && issue.IsPoster(ctx.Doer.ID)
	ctx.Data["HasIssuesOrPullsWritePermission"] = ctx.Repo.Permission.CanWriteIssuesOrPulls(issue.IsPull)

	// For files changed page
	PrepareBranchList(ctx)
	if ctx.Written() {
		return
	}

	ctx.Data["AllowedIssueReactions"] = setting.UI.Reactions

	ctx.Data["CanBlockUser"] = func(blocker, blockee *user_model.User) bool {
		return user_service.CanBlockUser(ctx, ctx.Doer, blocker, blockee)
	}
	if isShowAllCommits && pull.Flow == issues_model.PullRequestFlowGithub {
		if err := pull.LoadHeadRepo(ctx); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}

		if pull.HeadRepo != nil {
			if !pull.HasMerged && ctx.Doer != nil {
				headPerm, err := access_model.GetDoerRepoPermission(ctx, pull.HeadRepo, ctx.Doer)
				if err != nil {
					ctx.ServerErrorAuto(err)
					return
				}

				if issues_model.CanMaintainerWriteToBranch(ctx, headPerm, pull.HeadBranch, ctx.Doer) {
					ctx.Data["CanEditFile"] = true
					ctx.Data["EditFileTooltip"] = ctx.Tr("repo.editor.edit_this_file")
					ctx.Data["HeadRepoLink"] = pull.HeadRepo.Link()
					ctx.Data["HeadBranchName"] = pull.HeadBranch
					ctx.Data["BackToLink"] = setting.AppSubURL + ctx.Req.URL.RequestURI()
				}
			}
		}
	}

	ctx.HTML(http.StatusOK, tplPullFiles)
}

func ViewPullFilesForSingleCommit(ctx *context.Context) {
	// it doesn't support showing files from mergebase to the special commit
	// otherwise it will be ambiguous
	viewPullFiles(ctx, "", ctx.PathParam("sha"))
}

func ViewPullFilesForRange(ctx *context.Context) {
	viewPullFiles(ctx, ctx.PathParam("shaFrom"), ctx.PathParam("shaTo"))
}

func ViewPullFilesForAllCommitsOfPr(ctx *context.Context) {
	viewPullFiles(ctx, "", "")
}

// UpdatePullRequest merge PR's baseBranch into headBranch
func UpdatePullRequest(ctx *context.Context) {
	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	if issue.IsClosed {
		ctx.NotFound()
		return
	}
	if issue.PullRequest.HasMerged {
		ctx.NotFound()
		return
	}

	if err := issue.PullRequest.LoadBaseRepo(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if err := issue.PullRequest.LoadHeadRepo(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	userUpdateStyles, err := pull_service.CheckUserAllowedToUpdate(ctx, issue.PullRequest, ctx.Doer)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	rebase := userUpdateStyles.RebaseAllowed && (!userUpdateStyles.MergeAllowed || userUpdateStyles.DefaultUpdateStyle == repo_model.UpdateStyleRebase)
	if style := ctx.FormString("style"); style != "" {
		rebase = style == string(repo_model.UpdateStyleRebase)
	}
	if (rebase && !userUpdateStyles.RebaseAllowed) || (!rebase && !userUpdateStyles.MergeAllowed) {
		ctx.JSONError(ctx.Tr("repo.pulls.update_not_allowed"))
		return
	}

	message := ctx.Locale.TrString("repo.pulls.update_branch_button")

	if err = pull_service.Update(issue.PullRequest, ctx.Doer, message, rebase); err != nil {
		if pull_service.IsErrMergeConflicts(err) || pull_service.IsErrRebaseConflicts(err) {
			log.Debug("UpdatePullRequest: %v", err)
			ctx.JSONError(ctx.Tr("repo.pulls.merge_conflict"))
			return
		}
		log.Error("Update pull request failed: %v", err)
		ctx.JSONError(ctx.Tr("repo.paper.update_failed"))
		return
	}

	time.Sleep(100 * time.Millisecond) // TODO: it is really questionable whether the Sleep is useful here, need to figure out

	ctx.Flash.Success(ctx.Tr("repo.pulls.update_branch_success"))
	ctx.JSONRedirect(issue.Link())
}

// MergePullRequest response for merging pull request
func MergePullRequest(ctx *context.Context) {
	form := web.GetForm[*forms.MergePullRequestForm](ctx)
	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}

	pr := issue.PullRequest
	pr.Issue = issue
	pr.Issue.Repo = ctx.Repo.Repository

	manuallyMerged := repo_model.MergeStyle(form.Do) == repo_model.MergeStyleManuallyMerged

	mergeCheckType := pull_service.MergeCheckTypeGeneral
	if manuallyMerged {
		mergeCheckType = pull_service.MergeCheckTypeManually
	}

	// start with merging by checking
	if err := pull_service.CheckPullMergeable(ctx, ctx.Doer, &ctx.Repo.Permission, pr, mergeCheckType, repo_model.MergeStyle(form.Do), form.ForceMerge); err != nil {
		switch {
		case errors.Is(err, pull_service.ErrIsClosed):
			if issue.IsPull {
				ctx.JSONError(ctx.Tr("repo.pulls.is_closed"))
			} else {
				ctx.JSONError(ctx.Tr("repo.issues.closed_title"))
			}
		case errors.Is(err, pull_service.ErrNoPermissionToMerge):
			ctx.JSONError(ctx.Tr("repo.pulls.no_merge_access"))
		case errors.Is(err, pull_service.ErrHasMerged):
			ctx.JSONError(ctx.Tr("repo.pulls.has_merged"))
		case errors.Is(err, pull_service.ErrIsWorkInProgress):
			ctx.JSONError(ctx.Tr("repo.pulls.no_merge_wip"))
		case errors.Is(err, pull_service.ErrNotMergeableState):
			ctx.JSONError(ctx.Tr("repo.pulls.no_merge_not_ready"))
		case errors.Is(err, pull_service.ErrNotReadyToMerge):
			ctx.JSONError(ctx.Tr("repo.pulls.no_merge_not_ready"))
		case asymkey_service.IsErrWontSign(err):
			ctx.JSONError(ctx.Tr("repo.pulls.require_signed_wont_sign"))
		case errors.Is(err, pull_service.ErrHeadCommitsNotAllVerified):
			ctx.JSONError(ctx.Tr("repo.pulls.require_signed_head_commits_unverified"))
		default:
			ctx.ServerErrorAuto(err)
		}

		return
	}

	// handle manually-merged mark
	if manuallyMerged {
		if err := pull_service.MergedManually(ctx, pr, ctx.Doer, ctx.Repo.GitRepo, form.MergeCommitID); err != nil {
			switch {
			case pull_service.IsErrInvalidMergeStyle(err):
				ctx.JSONError(ctx.Tr("repo.pulls.invalid_merge_option"))
			case errors.Is(err, util.ErrInvalidArgument):
				ctx.JSONError(ctx.Tr("repo.pulls.wrong_commit_id"))
			default:
				ctx.ServerErrorAuto(err)
			}

			return
		}

		ctx.JSONRedirect(issue.Link())
		return
	}

	style := repo_model.MergeStyle(form.Do)
	message := strings.TrimSpace(form.MergeTitleField)
	if message == "" {
		title, body, err := pull_service.GetDefaultMergeMessage(ctx, ctx.Repo.GitRepo, pr, style)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		message = title
		if !ctx.Req.Form.Has("merge_message_field") && !form.HasMergeMessageField && style != repo_model.MergeStyleRebase && style != repo_model.MergeStyleFastForwardOnly {
			if style == repo_model.MergeStyleSquash {
				edits, err := pull_service.GetSquashMergeCommitMessages(ctx, pr)
				if err != nil {
					ctx.ServerErrorAuto(err)
					return
				}
				body = git.CommitMessageMerge(edits, body)
			}
			form.MergeMessageField = body
		}
	}

	form.MergeMessageField = strings.TrimSpace(form.MergeMessageField)
	if len(form.MergeMessageField) > 0 {
		message += "\n\n" + form.MergeMessageField
	}

	deleteBranchAfterMerge, err := pull_service.ShouldDeleteBranchAfterMerge(ctx, form.DeleteBranchAfterMerge, ctx.Repo.Repository, pr)
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if err := pull_service.Merge(ctx, pr.ID, ctx.Doer, style, form.HeadCommitID, message); err != nil {
		if pull_service.IsErrInvalidMergeStyle(err) {
			ctx.JSONError(ctx.Tr("repo.pulls.invalid_merge_option"))
		} else if pull_service.IsErrMergeConflicts(err) || pull_service.IsErrRebaseConflicts(err) {
			log.Debug("MergePullRequest: %v", err)
			ctx.Flash.Error(ctx.Tr("repo.pulls.merge_conflict"))
			ctx.JSONRedirect(issue.Link())
		} else if pull_service.IsErrMergeUnrelatedHistories(err) {
			log.Debug("MergeUnrelatedHistories error: %v", err)
			ctx.Flash.Error(ctx.Tr("repo.pulls.is_unrelated"))
			ctx.JSONRedirect(issue.Link())
		} else if git.IsErrPushOutOfDate(err) {
			log.Debug("MergePushOutOfDate error: %v", err)
			ctx.Flash.Error(ctx.Tr("repo.pulls.merge_out_of_date"))
			ctx.JSONRedirect(issue.Link())
		} else if pull_service.IsErrSHADoesNotMatch(err) {
			log.Debug("MergeHeadOutOfDate error: %v", err)
			ctx.Flash.Error(ctx.Tr("repo.pulls.head_out_of_date"))
			ctx.JSONRedirect(issue.Link())
		} else if _, ok := err.(*git.ErrPushRejected); ok {
			log.Debug("MergePushRejected error: %v", err)
			ctx.Flash.Error(ctx.Tr("repo.pulls.push_rejected"))
			ctx.JSONRedirect(issue.Link())
		} else {
			ctx.ServerErrorAuto(err)
		}
		return
	}
	log.Trace("Pull request merged: %d", pr.ID)

	if deleteBranchAfterMerge {
		deleteBranchAfterMergeAndFlashMessage(ctx, pr.ID)
	}
	ctx.JSONRedirect(issue.Link())
}

func deleteBranchAfterMergeAndFlashMessage(ctx *context.Context, prID int64) {
	var fullBranchName string
	err := repo_service.DeleteBranchAfterMerge(ctx, ctx.Doer, prID, &fullBranchName)
	if errors.Is(err, util.ErrPermissionDenied) || errors.Is(err, util.ErrNotExist) {
		// no need to show error to end users if no permission or branch not exist
		log.Debug("DeleteBranchAfterMerge (ignore unnecessary error): %v", err)
	} else if err != nil {
		ctx.FlashErrorAuto(err)
	}
}

func PullsNewRedirect(ctx *context.Context) {
	branchName := ctx.PathParam("*")
	repo := ctx.Repo.Repository
	ctx.Redirect(fmt.Sprintf("%s/compare/%s...%s?expand=1", repo.Link(),
		util.PathEscapeSegments(repo.DefaultBranch),
		util.PathEscapeSegments(branchName),
	))
}

// CompareAndPullRequestPost response for creating pull request
func CompareAndPullRequestPost(ctx *context.Context) {
	form := web.GetForm[*forms.CreateIssueForm](ctx)
	repo := ctx.Repo.Repository
	comparePageInfo := newComparePageInfo()
	err := comparePageInfo.parseCompareInfo(ctx, ctx.PathParam("*"))
	if err != nil {
		ctx.JSONErrorAuto(err)
		return
	}
	ci := comparePageInfo.compareInfo
	if ci.CompareBase == "" || ci.DirectComparison() {
		ctx.JSONError(ctx.Tr("repo.pulls.no_common_history"))
		return
	}
	validateRet := ValidateRepoMetasForCreateIssue(ctx, *form, true)
	if ctx.Written() {
		return
	}

	labelIDs, assigneeIDs := validateRet.LabelIDs, validateRet.AssigneeIDs

	var attachments []string
	if setting.Attachment.Enabled {
		attachments = form.Files
	}

	if ctx.HasError() {
		ctx.JSONError(ctx.GetErrMsg())
		return
	}

	// Check if a pull request already exists with the same head and base branch.
	pr, err := issues_model.GetUnmergedPullRequest(ctx, ci.HeadRepo.ID, repo.ID, ci.HeadRef.ShortName(), ci.BaseRef.ShortName(), issues_model.PullRequestFlowGithub)
	if err != nil && !issues_model.IsErrPullRequestNotExist(err) {
		ctx.ServerErrorAuto(err)
		return
	}
	if pr != nil {
		ctx.JSONError(ctx.Tr("repo.pulls.new.already_existed"))
		return
	}

	content := form.Content
	if filename := ctx.Req.Form.Get("template-file"); filename != "" {
		if template, err := issue_template.UnmarshalFromRepo(ctx, ctx.Repo.GitRepo, ctx.Repo.Repository.DefaultBranch, filename); err == nil {
			content = issue_template.RenderToMarkdown(template, ctx.Req.Form)
		}
	}

	if prefixes := setting.Repository.PullRequest.WorkInProgressPrefixes; ctx.FormBool("draft") && len(prefixes) > 0 && !issues_model.HasWorkInProgressPrefix(form.Title) {
		form.Title = strings.TrimSpace(prefixes[0]) + " " + form.Title
	}
	pullIssue := &issues_model.Issue{
		RepoID:   repo.ID,
		Repo:     repo,
		Title:    form.Title,
		PosterID: ctx.Doer.ID,
		Poster:   ctx.Doer,
		IsPull:   true,
		Content:  content,
	}
	pullRequest := &issues_model.PullRequest{
		HeadRepoID:          ci.HeadRepo.ID,
		BaseRepoID:          repo.ID,
		HeadBranch:          ci.HeadRef.ShortName(),
		BaseBranch:          ci.BaseRef.ShortName(),
		HeadRepo:            ci.HeadRepo,
		BaseRepo:            repo,
		MergeBase:           ci.CompareBase,
		Type:                issues_model.PullRequestGitea,
		AllowMaintainerEdit: form.AllowMaintainerEdit,
	}
	// FIXME: check error in the case two people send pull request at almost same time, give nice error prompt
	// instead of 500.
	prOpts := &pull_service.NewPullRequestOptions{
		Repo:            repo,
		Issue:           pullIssue,
		LabelIDs:        labelIDs,
		AttachmentUUIDs: attachments,
		PullRequest:     pullRequest,
		AssigneeIDs:     assigneeIDs,
		Reviewers:       validateRet.Reviewers,
		TeamReviewers:   validateRet.TeamReviewers,
	}
	if err := pull_service.NewPullRequest(ctx, ctx.Repo.Permission, prOpts); err != nil {
		var pushrejErr *git.ErrPushRejected
		switch {
		case errors.As(err, &pushrejErr):
			log.Debug("CompareAndPullRequestPost: %v", err)
			ctx.JSONError(ctx.Tr("repo.pulls.push_rejected"))
		default:
			ctx.JSONErrorAuto(err)
		}
		return
	}

	log.Trace("Pull request created: %d/%d", repo.ID, pullIssue.ID)
	ctx.JSONRedirect(pullIssue.Link())
}

// CleanUpPullRequest responses for delete merged branch when PR has been merged
// Used by "DeleteBranchLink" for "delete branch" button
func CleanUpPullRequest(ctx *context.Context) {
	issue, ok := getPullInfo(ctx)
	if !ok {
		return
	}
	deleteBranchAfterMergeAndFlashMessage(ctx, issue.PullRequest.ID)
	ctx.JSONRedirect(issue.Link())
}

// DownloadPullDiff render a pull's raw diff
func DownloadPullDiff(ctx *context.Context) {
	DownloadPullDiffOrPatch(ctx, false)
}

// DownloadPullPatch render a pull's raw patch
func DownloadPullPatch(ctx *context.Context) {
	DownloadPullDiffOrPatch(ctx, true)
}

// DownloadPullDiffOrPatch render a pull's raw diff or patch
func DownloadPullDiffOrPatch(ctx *context.Context, patch bool) {
	pr, err := issues_model.GetPullRequestByIndex(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("index"))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	binary := ctx.FormBool("binary")

	if err := pull_service.DownloadDiffOrPatch(ctx, pr, ctx, patch, binary); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
}

// UpdatePullRequestTarget change pull request's target branch
func UpdatePullRequestTarget(ctx *context.Context) {
	issue := GetActionIssue(ctx)
	if ctx.Written() {
		return
	}
	pr := issue.PullRequest
	if !issue.IsPull {
		ctx.HTTPError(http.StatusNotFound)
		return
	}

	if !ctx.IsSigned || (!issue.IsPoster(ctx.Doer.ID) && !ctx.Repo.Permission.CanWriteIssuesOrPulls(issue.IsPull)) {
		ctx.HTTPError(http.StatusForbidden)
		return
	}

	targetBranch := ctx.FormTrim("target_branch")
	if len(targetBranch) == 0 {
		ctx.HTTPError(http.StatusNoContent)
		return
	}

	if err := pull_service.ChangeTargetBranch(ctx, pr, ctx.Doer, targetBranch); err != nil {
		var prExistsErr issues_model.ErrPullRequestAlreadyExists
		switch {
		case git_model.IsErrBranchNotExist(err):
			errorMessage := ctx.Tr("form.target_branch_not_exist")

			ctx.Flash.Error(errorMessage)
			ctx.JSON(http.StatusBadRequest, map[string]any{
				"error":      err.Error(),
				"user_error": errorMessage,
			})
		case errors.As(err, &prExistsErr):
			RepoRelPath := ctx.Repo.Owner.Name + "/" + ctx.Repo.Repository.Name
			errorMessage := ctx.Tr("repo.pulls.has_pull_request", html.EscapeString(ctx.Repo.RepoLink+"/pulls/"+strconv.FormatInt(prExistsErr.IssueID, 10)), html.EscapeString(RepoRelPath), prExistsErr.IssueID) // FIXME: Creates url inside locale string

			ctx.Flash.Error(errorMessage)
			ctx.JSON(http.StatusConflict, map[string]any{
				"error":      err.Error(),
				"user_error": errorMessage,
			})
		case issues_model.IsErrIssueIsClosed(err):
			errorMessage := ctx.Tr("repo.pulls.is_closed")

			ctx.Flash.Error(errorMessage)
			ctx.JSON(http.StatusConflict, map[string]any{
				"error":      err.Error(),
				"user_error": errorMessage,
			})
		case pull_service.IsErrPullRequestHasMerged(err):
			errorMessage := ctx.Tr("repo.pulls.has_merged")

			ctx.Flash.Error(errorMessage)
			ctx.JSON(http.StatusConflict, map[string]any{
				"error":      err.Error(),
				"user_error": errorMessage,
			})
		case git_model.IsErrBranchesEqual(err):
			errorMessage := ctx.Tr("repo.pulls.nothing_to_compare")

			ctx.Flash.Error(errorMessage)
			ctx.JSON(http.StatusBadRequest, map[string]any{
				"error":      err.Error(),
				"user_error": errorMessage,
			})
		default:
			ctx.ServerErrorAuto(err)
		}
		return
	}
	ctx.JSON(http.StatusOK, map[string]any{
		"base_branch": pr.BaseBranch,
	})
}

// SetAllowEdits allow edits from maintainers to PRs
func SetAllowEdits(ctx *context.Context) {
	form := web.GetForm[*forms.UpdateAllowEditsForm](ctx)

	pr, err := issues_model.GetPullRequestByIndex(ctx, ctx.Repo.Repository.ID, ctx.PathParamInt64("index"))
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if err := pull_service.SetAllowEdits(ctx, ctx.Doer, pr, form.AllowMaintainerEdit); err != nil {
		if errors.Is(err, pull_service.ErrUserHasNoPermissionForAction) {
			ctx.HTTPError(http.StatusForbidden)
			return
		}
		ctx.ServerErrorAuto(err)
		return
	}

	ctx.JSON(http.StatusOK, map[string]any{
		"allow_maintainer_edit": pr.AllowMaintainerEdit,
	})
}
