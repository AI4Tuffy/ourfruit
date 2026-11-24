// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package release

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/commitstatus"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/repository"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	notify_service "github.com/AI4Tuffy/ourfruit/services/notify"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	commitstatus_service "github.com/AI4Tuffy/ourfruit/services/repository/commitstatus"
)

type paperNotifier struct {
	notify_service.NullNotifier
}

func newPaperNotifier() notify_service.Notifier {
	return &paperNotifier{}
}

func (n *paperNotifier) NewPullRequest(ctx context.Context, pr *issues_model.PullRequest, _ []*user_model.User) {
	validatePullManuscriptStatus(ctx, nil, pr, "")
}

func (n *paperNotifier) PullRequestSynchronized(ctx context.Context, doer *user_model.User, pr *issues_model.PullRequest, _, after string) {
	validatePullManuscriptStatus(ctx, doer, pr, after)
}

func (n *paperNotifier) MergePullRequest(ctx context.Context, doer *user_model.User, pr *issues_model.PullRequest) {
	autoPublishMergedPull(ctx, doer, pr)
}

func (n *paperNotifier) AutoMergePullRequest(ctx context.Context, doer *user_model.User, pr *issues_model.PullRequest) {
	autoPublishMergedPull(ctx, doer, pr)
}

func (n *paperNotifier) CreateRepository(ctx context.Context, _, _ *user_model.User, repo *repo_model.Repository) {
	syncRepoPaperMetadata(ctx, repo)
}

func (n *paperNotifier) MigrateRepository(ctx context.Context, _, _ *user_model.User, repo *repo_model.Repository) {
	syncRepoPaperMetadata(ctx, repo)
}

func (n *paperNotifier) ForkRepository(ctx context.Context, _ *user_model.User, _, repo *repo_model.Repository) {
	syncRepoPaperMetadata(ctx, repo)
}

func (n *paperNotifier) ChangeDefaultBranch(ctx context.Context, repo *repo_model.Repository) {
	syncRepoPaperMetadata(ctx, repo)
}

func (n *paperNotifier) PushCommits(ctx context.Context, _ *user_model.User, repo *repo_model.Repository, opts *repository.PushUpdateOptions, _ *repository.PushCommits) {
	if repo == nil || opts == nil || opts.IsDelRef() || opts.RefFullName != git.RefNameFromBranch(repo.DefaultBranch) {
		return
	}
	syncRepoPaperMetadata(ctx, repo)
}

func (n *paperNotifier) NewRelease(ctx context.Context, _ *user_model.User, rel *repo_model.Release) {
	syncReleasePaperMetadata(ctx, rel)
}

func (n *paperNotifier) UpdateRelease(ctx context.Context, _ *user_model.User, rel, _ *repo_model.Release) {
	syncReleasePaperMetadata(ctx, rel)
}

func (n *paperNotifier) DeleteRelease(ctx context.Context, _ *user_model.User, rel *repo_model.Release) {
	syncReleasePaperMetadata(ctx, rel)
}

func syncRepoPaperMetadata(ctx context.Context, repo *repo_model.Repository) {
	if repo == nil {
		return
	}
	if err := paper.SyncPaperMetadata(ctx, repo, nil); err != nil {
		log.Error("syncRepoPaperMetadata[%s]: %v", repo.FullName(), err)
	}
}

func syncReleasePaperMetadata(ctx context.Context, rel *repo_model.Release) {
	if rel == nil {
		return
	}
	if rel.Repo == nil {
		if err := rel.LoadAttributes(ctx); err != nil {
			log.Error("syncReleasePaperMetadata LoadAttributes[%d]: %v", rel.ID, err)
			return
		}
	}
	syncRepoPaperMetadata(ctx, rel.Repo)
}

func autoPublishMergedPull(ctx context.Context, doer *user_model.User, pr *issues_model.PullRequest) {
	if pr == nil {
		return
	}
	if err := pr.LoadBaseRepo(ctx); err != nil {
		log.Error("autoPublishMergedPull LoadBaseRepo: %v", err)
		return
	}
	if pr.BaseRepo == nil || pr.MergedCommitID == "" || pr.BaseRepo.IsArchived || pr.BaseBranch != pr.BaseRepo.DefaultBranch {
		return
	}
	relUnit, err := pr.BaseRepo.GetUnit(ctx, unit.TypeReleases)
	if err != nil || !relUnit.ReleasesConfig().AutoPublishOnMerge {
		return
	}
	if err := pr.LoadIssue(ctx); err != nil {
		log.Error("autoPublishMergedPull LoadIssue: %v", err)
		return
	}

	gitRepo, closer, err := git.RepositoryFromContextOrOpen(ctx, pr.BaseRepo)
	if err != nil {
		log.Error("autoPublishMergedPull OpenRepo[%s]: %v", pr.BaseRepo.FullName(), err)
		return
	}
	defer closer.Close()

	mergedCommit, err := gitRepo.GetCommit(ctx, pr.MergedCommitID)
	if err != nil {
		log.Error("autoPublishMergedPull GetCommit[%s]: %v", pr.MergedCommitID, err)
		return
	}
	res, err := paper.ValidateManuscript(ctx, gitRepo, mergedCommit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		log.Error("autoPublishMergedPull ValidateManuscript[%s]: %v", pr.BaseRepo.FullName(), err)
		return
	}
	if !res.Valid {
		log.Warn("autoPublishMergedPull skipped[%s@%s]: manuscript validation failed", pr.BaseRepo.FullName(), pr.MergedCommitID)
		return
	}

	publisher := doer
	if publisher == nil && pr.MergerID > 0 {
		publisher, _ = user_model.GetUserByID(ctx, pr.MergerID)
	}
	if publisher == nil {
		_ = pr.BaseRepo.LoadOwner(ctx)
		publisher = pr.BaseRepo.Owner
	}
	if publisher == nil {
		return
	}

	title := ""
	if pr.Issue != nil {
		title = strings.TrimSpace(pr.Issue.Title)
	}
	if title == "" {
		title = util.IfZero(strings.TrimSpace(res.Metadata.Title), "Published revision")
	}
	if utf8.RuneCountInString(title) > 255 {
		runes := []rune(title)
		title = string(runes[:255])
	}

	if _, err := PublishPaper(ctx, pr.BaseRepo, gitRepo, publisher, pr.MergedCommitID, title); err != nil {
		if errors.Is(err, util.ErrAlreadyExist) {
			return
		}
		log.Error("autoPublishMergedPull PublishPaper[%s@%s]: %v", pr.BaseRepo.FullName(), pr.MergedCommitID, err)
	}
}

func validatePullManuscriptStatus(ctx context.Context, doer *user_model.User, pr *issues_model.PullRequest, afterSHA string) {
	if pr == nil {
		return
	}
	if err := pr.LoadBaseRepo(ctx); err != nil {
		log.Error("validatePullManuscriptStatus LoadBaseRepo: %v", err)
		return
	}
	if pr.BaseRepo == nil {
		return
	}
	if err := pr.LoadIssue(ctx); err != nil {
		log.Error("validatePullManuscriptStatus LoadIssue: %v", err)
		return
	}

	gitRepo, closer, err := git.RepositoryFromContextOrOpen(ctx, pr.BaseRepo)
	if err != nil {
		log.Error("validatePullManuscriptStatus OpenRepo[%s]: %v", pr.BaseRepo.FullName(), err)
		return
	}
	defer closer.Close()

	headSHA := afterSHA
	if headSHA == "" {
		headSHA, err = gitRepo.GetRefCommitID(ctx, pr.GetGitHeadRefName())
		if err != nil {
			log.Warn("validatePullManuscriptStatus GetRefCommitID[%s]: %v", pr.GetGitHeadRefName(), err)
			return
		}
	}
	headCommit, err := gitRepo.GetCommit(ctx, headSHA)
	if err != nil {
		log.Warn("validatePullManuscriptStatus GetCommit[%s]: %v", headSHA, err)
		return
	}

	var baseCommit *git.Commit
	if c, err := gitRepo.GetBranchCommit(ctx, pr.BaseBranch); err == nil {
		baseCommit = c
	} else if pr.MergeBase != "" {
		baseCommit, _ = gitRepo.GetCommit(ctx, pr.MergeBase)
	}

	// Skip commit status on legacy code repositories that do not contain paper.md in either base or head.
	if !commitHasManuscript(ctx, gitRepo, headCommit) && !commitHasManuscript(ctx, gitRepo, baseCommit) {
		return
	}

	res, err := paper.ValidateManuscript(ctx, gitRepo, headCommit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		log.Error("validatePullManuscriptStatus ValidateManuscript[%s]: %v", pr.BaseRepo.FullName(), err)
		return
	}

	state := commitstatus.CommitStatusSuccess
	desc := "Manuscript preview passed"
	var warnings int
	for _, issue := range res.Issues {
		if issue.Severity == paper.ValidationSeverityWarning {
			warnings++
		}
	}
	if warnings > 0 {
		desc = fmt.Sprintf("Manuscript preview passed (%d warning)", warnings)
	}
	if !res.Valid {
		state = commitstatus.CommitStatusFailure
		desc = "Manuscript validation failed"
		for _, issue := range res.Issues {
			if issue.Severity == paper.ValidationSeverityError {
				desc = util.EllipsisDisplayString(issue.Message, 140)
				break
			}
		}
	}

	creator := doer
	if creator == nil && pr.Issue != nil {
		_ = pr.Issue.LoadPoster(ctx)
		creator = pr.Issue.Poster
	}
	if creator == nil {
		creator = user_model.NewGhostUser()
	}

	status := &git_model.CommitStatus{
		Context:     paper.ManuscriptCheckContext,
		State:       state,
		TargetURL:   fmt.Sprintf("%s/pulls/%d/preview", pr.BaseRepo.HTMLURL(ctx), pr.Index),
		Description: desc,
	}
	if err := commitstatus_service.CreateCommitStatus(ctx, pr.BaseRepo, creator, headCommit.ID.String(), status); err != nil {
		log.Error("validatePullManuscriptStatus CreateCommitStatus[%s@%s]: %v", pr.BaseRepo.FullName(), headCommit.ID.String(), err)
	}
}

func commitHasManuscript(ctx context.Context, gitRepo *git.Repository, commit *git.Commit) bool {
	if commit == nil {
		return false
	}
	_, err := paper.ManuscriptEntry(ctx, gitRepo, commit)
	return err == nil
}
