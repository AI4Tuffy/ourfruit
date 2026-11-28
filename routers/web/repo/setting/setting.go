// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

import (
	"errors"
	"html/template"
	"net/http"
	"strings"

	audit_model "github.com/AI4Tuffy/ourfruit/models/audit"
	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	unit_model "github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/indexer/code"
	issue_indexer "github.com/AI4Tuffy/ourfruit/modules/indexer/issues"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/modules/validation"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	repo_router "github.com/AI4Tuffy/ourfruit/routers/web/repo"
	"github.com/AI4Tuffy/ourfruit/services/audit"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/forms"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"

	"xorm.io/xorm/convert"
)

const (
	tplSettingsOptions templates.TplName = "repo/settings/options"
	tplCollaboration   templates.TplName = "repo/settings/collaboration"
	tplBranches        templates.TplName = "repo/settings/branches"
	tplGithooks        templates.TplName = "repo/settings/githooks"
	tplGithookEdit     templates.TplName = "repo/settings/githook_edit"
)

type selectOption struct {
	Value    string
	Text     template.HTML
	Selected bool
}

func canManageRepoDangerZone(ctx *context.Context) bool {
	if !access_model.CanDoerManageRepoDangerZone(ctx, ctx.Doer, ctx.Repo.Repository, &ctx.Repo.Permission) {
		ctx.JSONErrorNotFound()
		return false
	}
	return true
}

// SettingsCtxData is a middleware that sets all the general context data for the
// settings template.
func SettingsCtxData(ctx *context.Context) {
	ctx.Data["Title"] = ctx.Tr("repo.settings.options")
	ctx.Data["PageIsSettingsOptions"] = true
	ctx.Data["ForcePrivate"] = setting.Repository.ForcePrivate
	ctx.Data["CanManagerDangerZone"] = access_model.CanDoerManageRepoDangerZone(ctx, ctx.Doer, ctx.Repo.Repository, &ctx.Repo.Permission)

	signing, _ := git.GetSigningKey(ctx)
	ctx.Data["SigningKeyAvailable"] = signing != nil
	ctx.Data["SigningSettings"] = setting.Repository.Signing
	ctx.Data["IsRepoIndexerEnabled"] = setting.Indexer.RepoIndexerEnabled
	preparePullRequestSettings(ctx)

	if ctx.Doer.IsAdmin {
		if setting.Indexer.RepoIndexerEnabled {
			status, err := repo_model.GetIndexerStatus(ctx, ctx.Repo.Repository, repo_model.RepoIndexerTypeCode)
			if err != nil {
				ctx.ServerErrorAuto(err)
				return
			}
			ctx.Data["CodeIndexerStatus"] = status
		}
	}

	repo_router.PrepareBranchList(ctx)
	if ctx.Written() {
		return
	}
}

func preparePullRequestSettings(ctx *context.Context) {
	defaultUpdateStyle := repo_model.UpdateStyleMerge
	if ctx.Repo.Repository.UnitEnabled(ctx, unit_model.TypePullRequests) {
		prUnit := ctx.Repo.Repository.MustGetUnit(ctx, unit_model.TypePullRequests)
		defaultUpdateStyle = util.IfZero(prUnit.PullRequestsConfig().DefaultUpdateStyle, repo_model.UpdateStyleMerge)
	}

	updateBranchText := ctx.Tr("repo.pulls.update_branch")
	rebaseUpdateText := ctx.Tr("repo.pulls.update_branch_rebase")
	defaultUpdateStyleText := updateBranchText
	if defaultUpdateStyle == repo_model.UpdateStyleRebase {
		defaultUpdateStyleText = rebaseUpdateText
	}

	ctx.Data["PullsDefaultUpdateStyleText"] = defaultUpdateStyleText
	ctx.Data["PullsDefaultUpdateStyleOptions"] = []selectOption{
		{
			Value:    string(repo_model.UpdateStyleMerge),
			Text:     updateBranchText,
			Selected: defaultUpdateStyle == repo_model.UpdateStyleMerge,
		},
		{
			Value:    string(repo_model.UpdateStyleRebase),
			Text:     rebaseUpdateText,
			Selected: defaultUpdateStyle == repo_model.UpdateStyleRebase,
		},
	}
}

// Settings show a repository's settings page
func Settings(ctx *context.Context) {
	ctx.HTML(http.StatusOK, tplSettingsOptions)
}

// SettingsPost response for changes of a repository
func SettingsPost(ctx *context.Context) {
	ctx.Data["ForcePrivate"] = setting.Repository.ForcePrivate

	signing, _ := git.GetSigningKey(ctx)
	ctx.Data["SigningKeyAvailable"] = signing != nil
	ctx.Data["SigningSettings"] = setting.Repository.Signing
	ctx.Data["IsRepoIndexerEnabled"] = setting.Indexer.RepoIndexerEnabled

	switch ctx.FormString("action") {
	case "update":
		handleSettingsPostUpdate(ctx)
	case "advanced":
		handleSettingsPostAdvanced(ctx)
	case "signing":
		handleSettingsPostSigning(ctx)
	case "admin":
		handleSettingsPostAdmin(ctx)
	case "admin_index":
		handleSettingsPostAdminIndex(ctx)
	case "transfer":
		handleSettingsPostTransfer(ctx)
	case "cancel_transfer":
		handleSettingsPostCancelTransfer(ctx)
	case "delete":
		handleSettingsPostDelete(ctx)
	case "archive":
		handleSettingsPostArchive(ctx)
	case "unarchive":
		handleSettingsPostUnarchive(ctx)
	case "visibility":
		handleSettingsPostVisibility(ctx)
	default:
		ctx.NotFound()
	}
}

func handleSettingsPostUpdate(ctx *context.Context) {
	form := web.GetForm[*forms.RepoSettingForm](ctx)
	repo := ctx.Repo.Repository
	if ctx.HasError() {
		ctx.HTML(http.StatusOK, tplSettingsOptions)
		return
	}

	newRepoName := form.RepoName
	// Check if repository name has been changed.
	if !strings.EqualFold(repo.LowerName, newRepoName) {
		// Close the GitRepo if open
		if ctx.Repo.GitRepo != nil {
			ctx.Repo.GitRepo.Close()
			ctx.Repo.GitRepo = nil
		}
		if err := repo_service.ChangeRepositoryName(ctx, ctx.Doer, repo, newRepoName); err != nil {
			ctx.Data["Err_RepoName"] = true
			var errNameReserved db.ErrNameReserved
			var errNamePatternNotAllowed db.ErrNamePatternNotAllowed
			switch {
			case repo_model.IsErrRepoAlreadyExist(err):
				ctx.RenderWithErrDeprecated(ctx.Tr("form.repo_name_been_taken"), tplSettingsOptions, &form)
			case errors.As(err, &errNameReserved):
				ctx.RenderWithErrDeprecated(ctx.Tr("repo.form.name_reserved", errNameReserved.Name), tplSettingsOptions, &form)
			case repo_model.IsErrRepoFilesAlreadyExist(err):
				ctx.Data["Err_RepoName"] = true
				ctx.RenderWithErrDeprecated(ctx.Tr("form.repository_files_already_exist"), tplSettingsOptions, form)
			case errors.As(err, &errNamePatternNotAllowed):
				ctx.RenderWithErrDeprecated(ctx.Tr("repo.form.name_pattern_not_allowed", errNamePatternNotAllowed.Pattern), tplSettingsOptions, &form)
			default:
				ctx.ServerErrorAuto(err)
			}
			return
		}

		log.Trace("Repository name changed: %s/%s -> %s", ctx.Repo.Owner.Name, repo.Name, newRepoName)
	}
	// In case it's just a case change.
	repo.Name = newRepoName
	repo.LowerName = strings.ToLower(newRepoName)
	repo.Description = form.Description
	repo.Website = form.Website

	if err := repo_service.UpdateRepository(ctx, repo, false); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	log.Trace("Repository basic settings updated: %s/%s", ctx.Repo.Owner.Name, repo.Name)

	ctx.Flash.Success(ctx.Tr("repo.settings.update_settings_success"))
	ctx.Redirect(repo.Link() + "/settings")
}

func newRepoUnit(repo *repo_model.Repository, unitType unit_model.Type, config convert.Conversion) repo_model.RepoUnit {
	repoUnit := repo_model.RepoUnit{RepoID: repo.ID, Type: unitType, Config: config}
	for _, u := range repo.Units {
		if u.Type == unitType {
			repoUnit.EveryoneAccessMode = u.EveryoneAccessMode
			repoUnit.AnonymousAccessMode = u.AnonymousAccessMode
		}
	}
	return repoUnit
}

func handleSettingsPostAdvanced(ctx *context.Context) {
	form := web.GetForm[*forms.RepoSettingForm](ctx)
	repo := ctx.Repo.Repository
	var repoChanged bool
	var units []repo_model.RepoUnit
	var deleteUnitTypes []unit_model.Type

	if repo.CloseIssuesViaCommitInAnyBranch != form.EnableCloseIssuesViaCommitInAnyBranch {
		repo.CloseIssuesViaCommitInAnyBranch = form.EnableCloseIssuesViaCommitInAnyBranch
		repoChanged = true
	}

	if form.EnableCode && !unit_model.TypeCode.UnitGlobalDisabled() {
		units = append(units, newRepoUnit(repo, unit_model.TypeCode, nil))
	} else if !unit_model.TypeCode.UnitGlobalDisabled() {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeCode)
	}

	if form.EnableExternalTracker && !unit_model.TypeExternalTracker.UnitGlobalDisabled() {
		if (!form.EnableInternalTracker || form.ExternalTrackerURL != "") && !validation.IsValidURL(form.ExternalTrackerURL) {
			ctx.JSONError(ctx.Tr("repo.settings.external_tracker_url_error"))
			return
		}
		if form.TrackerURLFormat != "" && !validation.IsValidExternalTrackerURLFormat(form.TrackerURLFormat) {
			ctx.JSONError(ctx.Tr("repo.settings.tracker_url_format_error"))
			return
		}
		if form.EnableInternalTracker && (form.TrackerIssueStyle == "" || form.TrackerIssueStyle == markup.IssueNameStyleNumeric) {
			ctx.JSONError(ctx.Tr("repo.settings.tracker_issue_style_desc"))
			return
		}
		units = append(units, newRepoUnit(repo, unit_model.TypeExternalTracker, &repo_model.ExternalTrackerConfig{
			ExternalTrackerURL:           form.ExternalTrackerURL,
			ExternalTrackerFormat:        form.TrackerURLFormat,
			ExternalTrackerStyle:         form.TrackerIssueStyle,
			ExternalTrackerRegexpPattern: form.ExternalTrackerRegexpPattern,
		}))
	} else {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeExternalTracker)
	}

	if form.EnableInternalTracker && !unit_model.TypeIssues.UnitGlobalDisabled() {
		units = append(units, newRepoUnit(repo, unit_model.TypeIssues, &repo_model.IssuesConfig{
			EnableDependencies:  form.EnableIssueDependencies,
			CreationRestriction: form.IssuesCreationRestriction,
		}))
	} else {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeIssues)
	}

	if form.EnableReleases && !unit_model.TypeReleases.UnitGlobalDisabled() {
		relCfg := &repo_model.ReleasesConfig{AutoPublishOnMerge: form.ReleasesAutoPublishOnMerge}
		if relCfg.AutoPublishOnMerge {
			existing := repo.MustGetUnit(ctx, unit_model.TypeReleases).ReleasesConfig()
			if existing.AutoPublishOnMerge && existing.AutoPublishEnabledByID > 0 {
				relCfg.AutoPublishEnabledByID = existing.AutoPublishEnabledByID
				relCfg.AutoPublishEnabledByName = existing.AutoPublishEnabledByName
			} else if ctx.Doer != nil {
				relCfg.AutoPublishEnabledByID = ctx.Doer.ID
				relCfg.AutoPublishEnabledByName = ctx.Doer.Name
			}
		}
		units = append(units, newRepoUnit(repo, unit_model.TypeReleases, relCfg))
	} else if !unit_model.TypeReleases.UnitGlobalDisabled() {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeReleases)
	}

	if form.EnablePulls && !unit_model.TypePullRequests.UnitGlobalDisabled() {
		defaultUpdateStyle := util.IfZero(repo_model.UpdateStyle(form.PullsDefaultUpdateStyle), repo_model.UpdateStyleMerge)
		prConfig := &repo_model.PullRequestsConfig{
			IgnoreWhitespaceConflicts:     form.PullsIgnoreWhitespace,
			AllowMerge:                    form.PullsAllowMerge,
			AllowRebase:                   form.PullsAllowRebase,
			AllowRebaseMerge:              form.PullsAllowRebaseMerge,
			AllowSquash:                   form.PullsAllowSquash,
			AllowFastForwardOnly:          form.PullsAllowFastForwardOnly,
			AllowManualMerge:              form.PullsAllowManualMerge,
			AutodetectManualMerge:         form.EnableAutodetectManualMerge,
			AllowMergeUpdate:              form.PullsAllowMergeUpdate,
			AllowRebaseUpdate:             form.PullsAllowRebaseUpdate,
			DefaultUpdateStyle:            defaultUpdateStyle,
			DefaultDeleteBranchAfterMerge: form.DefaultDeleteBranchAfterMerge,
			DefaultMergeStyle:             repo_model.MergeStyle(form.PullsDefaultMergeStyle),
			DefaultSquashMergeMessage:     util.IfZero(repo_model.SquashMergeMessage(form.PullsDefaultSquashMergeMessage), repo_model.DefaultPullRequestsConfig().DefaultSquashMergeMessage),
			DefaultAllowMaintainerEdit:    form.DefaultAllowMaintainerEdit,
			DefaultTargetBranch:           strings.TrimSpace(form.DefaultTargetBranch),
			CreationRestriction:           form.PullsCreationRestriction,
		}
		if err := prConfig.ValidateUpdateSettings(); err != nil {
			ctx.JSONErrorAuto(err)
			return
		}
		if !prConfig.DefaultSquashMergeMessage.IsValid() {
			ctx.JSONErrorAuto(util.NewInvalidArgumentErrorf("invalid default squash merge message: %s", prConfig.DefaultSquashMergeMessage))
			return
		}
		units = append(units, newRepoUnit(repo, unit_model.TypePullRequests, prConfig))
	} else if !unit_model.TypePullRequests.UnitGlobalDisabled() {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypePullRequests)
	}

	if len(units) == 0 {
		ctx.JSONError(ctx.Tr("repo.settings.update_settings_no_unit"))
		return
	}

	if err := repo_service.UpdateRepositoryUnits(ctx, repo, units, deleteUnitTypes); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if repoChanged {
		if err := repo_service.UpdateRepository(ctx, repo, false); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
	}

	ctx.Flash.Success(ctx.Tr("repo.settings.update_settings_success"))
	ctx.JSONRedirect("")
}

func handleSettingsPostSigning(ctx *context.Context) {
	form := web.GetForm[*forms.RepoSettingForm](ctx)
	repo := ctx.Repo.Repository
	trustModel := repo_model.ToTrustModel(form.TrustModel)
	if trustModel != repo.TrustModel {
		repo.TrustModel = trustModel
		if err := repo_model.UpdateRepositoryColsNoAutoTime(ctx, repo, "trust_model"); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}

		audit.Record(ctx, audit_model.RepositorySigningVerification, repo, "trust_model", repo.TrustModel.String())

		log.Trace("Repository signing settings updated: %s/%s", ctx.Repo.Owner.Name, repo.Name)
	}

	ctx.Flash.Success(ctx.Tr("repo.settings.update_settings_success"))
	ctx.Redirect(ctx.Repo.RepoLink + "/settings")
}

func handleSettingsPostAdmin(ctx *context.Context) {
	if !ctx.Doer.IsAdmin {
		ctx.HTTPError(http.StatusForbidden)
		return
	}

	repo := ctx.Repo.Repository
	form := web.GetForm[*forms.RepoSettingForm](ctx)
	if repo.IsFsckEnabled != form.EnableHealthCheck {
		repo.IsFsckEnabled = form.EnableHealthCheck
		if err := repo_model.UpdateRepositoryColsNoAutoTime(ctx, repo, "is_fsck_enabled"); err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		log.Trace("Repository admin settings updated: %s/%s", ctx.Repo.Owner.Name, repo.Name)
	}

	ctx.Flash.Success(ctx.Tr("repo.settings.update_settings_success"))
	ctx.Redirect(ctx.Repo.RepoLink + "/settings")
}

func handleSettingsPostAdminIndex(ctx *context.Context) {
	form := web.GetForm[*forms.RepoSettingForm](ctx)
	repo := ctx.Repo.Repository
	if !ctx.Doer.IsAdmin {
		ctx.HTTPError(http.StatusForbidden)
		return
	}

	switch form.RequestReindexType {
	case "code":
		if !setting.Indexer.RepoIndexerEnabled {
			ctx.HTTPError(http.StatusForbidden)
			return
		}
		code.UpdateRepoIndexer(ctx.Repo.Repository)
	default:
		ctx.NotFound()
		return
	}

	log.Trace("Repository reindex for %s requested: %s/%s", form.RequestReindexType, ctx.Repo.Owner.Name, repo.Name)

	ctx.Flash.Success(ctx.Tr("repo.settings.reindex_requested"))
	ctx.Redirect(ctx.Repo.RepoLink + "/settings")
}

func handleSettingsPostTransfer(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	form := web.GetForm[*forms.RepoSettingForm](ctx)
	repo := ctx.Repo.Repository
	if repo.FullName() != form.RepoName {
		ctx.JSONError(ctx.Tr("form.enterred_invalid_repo_name"))
		return
	}

	newOwner, err := user_model.GetUserByName(ctx, ctx.FormString("new_owner_name"))
	if err != nil {
		if user_model.IsErrUserNotExist(err) {
			ctx.JSONError(ctx.Tr("form.enterred_invalid_owner_name"))
			return
		}
		ctx.ServerErrorAuto(err)
		return
	}

	if newOwner.Type == user_model.UserTypeOrganization {
		if !ctx.Doer.IsAdmin && newOwner.Visibility == structs.VisibleTypePrivate && !organization.OrgFromUser(newOwner).HasMemberWithUserID(ctx, ctx.Doer.ID) {
			// The user shouldn't know about this organization
			ctx.JSONError(ctx.Tr("form.enterred_invalid_owner_name"))
			return
		}
	}

	// Close the GitRepo if open
	if ctx.Repo.GitRepo != nil {
		ctx.Repo.GitRepo.Close()
		ctx.Repo.GitRepo = nil
	}

	oldFullname := repo.FullName()
	if err := repo_service.StartRepositoryTransfer(ctx, ctx.Doer, newOwner, repo, nil); err != nil {
		if repo_model.IsErrRepoAlreadyExist(err) {
			ctx.JSONError(ctx.Tr("repo.settings.new_owner_has_same_repo"))
		} else if repo_model.IsErrRepoTransferInProgress(err) {
			ctx.JSONError(ctx.Tr("repo.settings.transfer_in_progress"))
		} else if errLimitReached, ok := err.(repo_service.LimitReachedError); ok {
			limit := errLimitReached.Limit
			ctx.JSONError(ctx.TrN(limit, "repo.form.reach_limit_of_creation_1", "repo.form.reach_limit_of_creation_n", limit))
		} else if errors.Is(err, user_model.ErrBlockedUser) {
			ctx.JSONError(ctx.Tr("repo.settings.transfer.blocked_user"))
		} else {
			ctx.ServerErrorAuto(err)
		}

		return
	}

	if ctx.Repo.Repository.Status == repo_model.RepositoryPendingTransfer {
		log.Trace("Repository transfer process was started: %s/%s -> %s", ctx.Repo.Owner.Name, repo.Name, newOwner)
		ctx.Flash.Success(ctx.Tr("repo.settings.transfer_started", newOwner.DisplayName()))
	} else {
		log.Trace("Repository transferred: %s -> %s", oldFullname, ctx.Repo.Repository.FullName())
		ctx.Flash.Success(ctx.Tr("repo.settings.transfer_succeed"))
	}
	ctx.JSONRedirect(repo.Link() + "/settings")
}

func handleSettingsPostCancelTransfer(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	repo := ctx.Repo.Repository
	repoTransfer, err := repo_model.GetPendingRepositoryTransfer(ctx, ctx.Repo.Repository)
	if err != nil {
		if repo_model.IsErrNoPendingTransfer(err) {
			ctx.Flash.Error("repo.settings.transfer_abort_invalid")
			ctx.Redirect(repo.Link() + "/settings")
		} else {
			ctx.ServerErrorAuto(err)
		}
		return
	}

	if err := repo_service.CancelRepositoryTransfer(ctx, repoTransfer, ctx.Doer); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	log.Trace("Repository transfer process was cancelled: %s/%s ", ctx.Repo.Owner.Name, repo.Name)
	ctx.Flash.Success(ctx.Tr("repo.settings.transfer_abort_success", repoTransfer.Recipient.Name))
	ctx.Redirect(repo.Link() + "/settings")
}

func handleSettingsPostDelete(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	form := web.GetForm[*forms.RepoSettingForm](ctx)
	repo := ctx.Repo.Repository
	if repo.FullName() != form.RepoName {
		ctx.JSONError(ctx.Tr("form.enterred_invalid_repo_name"))
		return
	}

	// Close the gitrepository before doing this.
	if ctx.Repo.GitRepo != nil {
		ctx.Repo.GitRepo.Close()
	}

	if err := repo_service.DeleteRepository(ctx, ctx.Doer, ctx.Repo.Repository, true); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	log.Trace("Repository deleted: %s/%s", ctx.Repo.Owner.Name, repo.Name)

	ctx.Flash.Success(ctx.Tr("repo.settings.deletion_success"))
	ctx.JSONRedirect(ctx.Repo.Owner.DashboardLink())
}

func handleSettingsPostArchive(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	repo := ctx.Repo.Repository
	if repo.IsMirror {
		ctx.Flash.Error(ctx.Tr("repo.settings.archive.error_ismirror"))
		ctx.Redirect(ctx.Repo.RepoLink + "/settings")
		return
	}

	if err := repo_model.SetArchiveRepoState(ctx, repo, true); err != nil {
		log.Error("Tried to archive a repo: %s", err)
		ctx.Flash.Error(ctx.Tr("repo.settings.archive.error"))
		ctx.Redirect(ctx.Repo.RepoLink + "/settings")
		return
	}

	// update issue indexer
	issue_indexer.UpdateRepoIndexer(ctx, repo.ID)

	audit.Record(ctx, audit_model.RepositoryArchive, repo)

	ctx.Flash.Success(ctx.Tr("repo.settings.archive.success"))

	log.Trace("Repository was archived: %s/%s", ctx.Repo.Owner.Name, repo.Name)
	ctx.Redirect(ctx.Repo.RepoLink + "/settings")
}

func handleSettingsPostUnarchive(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	repo := ctx.Repo.Repository
	if err := repo_model.SetArchiveRepoState(ctx, repo, false); err != nil {
		log.Error("Tried to unarchive a repo: %s", err)
		ctx.Flash.Error(ctx.Tr("repo.settings.unarchive.error"))
		ctx.Redirect(ctx.Repo.RepoLink + "/settings")
		return
	}

	// update issue indexer
	issue_indexer.UpdateRepoIndexer(ctx, repo.ID)

	audit.Record(ctx, audit_model.RepositoryUnarchive, repo)

	ctx.Flash.Success(ctx.Tr("repo.settings.unarchive.success"))

	log.Trace("Repository was un-archived: %s/%s", ctx.Repo.Owner.Name, repo.Name)
	ctx.Redirect(ctx.Repo.RepoLink + "/settings")
}

func handleSettingsPostVisibility(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	repo := ctx.Repo.Repository
	if repo.IsFork {
		ctx.JSONError(ctx.Tr("repo.settings.visibility.fork_error"))
		return
	}

	private := ctx.FormOptionalBool("private").ValueOrDefault(true) // default to true for privacy & safety

	// when ForcePrivate enabled, you could change public repo to private, only site admin users can change private to public
	if !private && setting.Repository.ForcePrivate && !ctx.Doer.IsAdmin {
		ctx.JSONError(ctx.Tr("form.repository_force_private"))
		return
	}
	if private && repo.FullName() != ctx.FormString("confirm_repo_name") {
		ctx.JSONError(ctx.Tr("form.enterred_invalid_repo_name"))
		return
	}

	err := repo_service.MakeRepoPrivate(ctx, repo, private)
	if err != nil {
		log.Error("Tried to change the visibility of the repo: %s", err)
		ctx.JSONError(ctx.Tr("repo.settings.visibility.error"))
		return
	}

	ctx.Flash.Success(ctx.Tr("repo.settings.visibility.success"))
	ctx.JSONRedirect(ctx.Repo.RepoLink + "/settings")
}
