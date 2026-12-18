// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package setting

import (
	"errors"
	"net/http"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	unit_model "github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
	"github.com/AI4Tuffy/ourfruit/modules/web"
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
}

// Settings show a repository's settings page
func Settings(ctx *context.Context) {
	ctx.HTML(http.StatusOK, tplSettingsOptions)
}

// SettingsPost response for changes of a repository
func SettingsPost(ctx *context.Context) {
	ctx.Data["ForcePrivate"] = setting.Repository.ForcePrivate

	switch ctx.FormString("action") {
	case "update":
		handleSettingsPostUpdate(ctx)
	case "advanced":
		handleSettingsPostAdvanced(ctx)
	case "signing":
		handleSettingsPostSigning(ctx)
	case "admin":
		handleSettingsPostAdmin(ctx)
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
	var units []repo_model.RepoUnit
	var deleteUnitTypes []unit_model.Type

	if form.EnableCode && !unit_model.TypeCode.UnitGlobalDisabled() {
		codeCfg := &repo_model.CodeConfig{AutoPublishOnMerge: form.ReleasesAutoPublishOnMerge}
		if codeCfg.AutoPublishOnMerge {
			existing := repo.MustGetUnit(ctx, unit_model.TypeCode).CodeConfig()
			if existing.AutoPublishOnMerge && existing.AutoPublishEnabledByID > 0 {
				codeCfg.AutoPublishEnabledByID = existing.AutoPublishEnabledByID
				codeCfg.AutoPublishEnabledByName = existing.AutoPublishEnabledByName
			} else if ctx.Doer != nil {
				codeCfg.AutoPublishEnabledByID = ctx.Doer.ID
				codeCfg.AutoPublishEnabledByName = ctx.Doer.Name
			}
		}
		units = append(units, newRepoUnit(repo, unit_model.TypeCode, codeCfg))
	} else if !unit_model.TypeCode.UnitGlobalDisabled() {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeCode)
	}

	if form.EnableInternalTracker && !unit_model.TypeIssues.UnitGlobalDisabled() {
		units = append(units, newRepoUnit(repo, unit_model.TypeIssues, &repo_model.IssuesConfig{
			CreationRestriction: form.IssuesCreationRestriction,
		}))
	} else {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeIssues)
	}

	if form.EnablePulls && !unit_model.TypePullRequests.UnitGlobalDisabled() {
		prConfig := *repo.MustGetUnit(ctx, unit_model.TypePullRequests).PullRequestsConfig()
		if form.PullsCreationRestriction != "" {
			prConfig.CreationRestriction = form.PullsCreationRestriction
		}
		units = append(units, newRepoUnit(repo, unit_model.TypePullRequests, &prConfig))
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

	if err := repo_service.DeleteRepository(ctx, ctx.Doer, ctx.Repo.Repository); err != nil {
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

	ctx.Flash.Success(ctx.Tr("repo.settings.unarchive.success"))

	log.Trace("Repository was un-archived: %s/%s", ctx.Repo.Owner.Name, repo.Name)
	ctx.Redirect(ctx.Repo.RepoLink + "/settings")
}

func handleSettingsPostVisibility(ctx *context.Context) {
	if !canManageRepoDangerZone(ctx) {
		return
	}

	repo := ctx.Repo.Repository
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
