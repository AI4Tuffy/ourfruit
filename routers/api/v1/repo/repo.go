// Copyright 2014 The Gogs Authors. All rights reserved.
// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/perm"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	unit_model "github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	repo_module "github.com/AI4Tuffy/ourfruit/modules/repository"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/modules/validation"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/routers/api/v1/utils"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/convert"
	paper_service "github.com/AI4Tuffy/ourfruit/services/paper"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
)

// Search repositories via options
func Search(ctx *context.APIContext) {
	private := ctx.IsSigned && (ctx.FormString("private") == "" || ctx.FormBool("private"))

	opts := repo_model.SearchRepoOptions{
		ListOptions:        utils.GetListOptions(ctx),
		Actor:              ctx.Doer,
		Keyword:            ctx.FormTrim("q"),
		OwnerID:            ctx.FormInt64("uid"),
		PriorityOwnerID:    ctx.FormInt64("priority_owner_id"),
		TeamID:             ctx.FormInt64("team_id"),
		TopicOnly:          ctx.FormBool("topic"),
		Collaborate:        optional.None[bool](),
		Private:            private,
		StarredByID:        ctx.FormInt64("starredBy"),
		IncludeDescription: ctx.FormBool("includeDesc"),
	}

	if ctx.FormBool("exclusive") {
		opts.Collaborate = optional.Some(false)
	}

	mode := ctx.FormString("mode")
	switch mode {
	case "source":
		opts.Mirror = optional.Some(false)
	case "mirror":
		opts.Mirror = optional.Some(true)
	case "collaborative":
		opts.Mirror = optional.Some(false)
		opts.Collaborate = optional.Some(true)
	case "":
	default:
		ctx.APIError(http.StatusUnprocessableEntity, "invalid search mode")
		return
	}

	if ctx.FormString("archived") != "" {
		opts.Archived = optional.Some(ctx.FormBool("archived"))
	}

	if ctx.FormString("is_private") != "" {
		opts.IsPrivate = optional.Some(ctx.FormBool("is_private"))
	}

	orderBy, ok := utils.ResolveSortOrder(ctx, repo_model.OrderByMap, "")
	if !ok {
		return
	}
	opts.OrderBy = orderBy
	if ctx.FormString("view") != "" || ctx.FormString("min_evidence") != "" {
		if err := opts.SetPaperView(util.IfZero(ctx.FormString("view"), "latest"), ctx.FormString("min_evidence")); err != nil {
			ctx.APIErrorAuto(err)
			return
		}
	}

	repos, count, err := repo_model.SearchRepository(ctx, opts)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, api.SearchError{
			OK:    false,
			Error: err.Error(),
		})
		return
	}

	results := make([]*api.Repository, len(repos))
	for i, repo := range repos {
		if err = repo.LoadOwner(ctx); err != nil {
			ctx.JSON(http.StatusInternalServerError, api.SearchError{
				OK:    false,
				Error: err.Error(),
			})
			return
		}
		permission, err := access_model.GetDoerRepoPermission(ctx, repo, ctx.Doer)
		if err != nil {
			ctx.JSON(http.StatusInternalServerError, api.SearchError{
				OK:    false,
				Error: err.Error(),
			})
		}
		results[i] = convert.ToRepo(ctx, repo, permission)
	}
	ctx.SetLinkHeader(count, opts.PageSize)
	ctx.SetTotalCountHeader(count)
	ctx.JSON(http.StatusOK, api.SearchResults{
		OK:   true,
		Data: results,
	})
}

// CreateUserRepo create a repository for a user
func CreateUserRepo(ctx *context.APIContext, owner *user_model.User, opt api.CreateRepoOption) {
	// If the readme template does not exist, a 400 will be returned.
	if opt.AutoInit && len(opt.Readme) > 0 && !slices.Contains(repo_module.Readmes, opt.Readme) {
		ctx.APIError(http.StatusBadRequest, fmt.Sprintf("readme template does not exist, available templates: %v", repo_module.Readmes))
		return
	}

	var refs []paper_service.Reference
	if opt.Cite != "" {
		name, version, ok := strings.Cut(opt.Cite, "@")
		relation := paper_model.CitationRelation(util.IfZero(opt.Relation, "extends"))
		if !ok || version == "" || !relation.IsValid() || !opt.AutoInit {
			ctx.APIErrorAuto(util.ErrInvalidArgument)
			return
		}
		ref := paper_service.Reference{Paper: name, Version: version, Relation: string(relation)}
		source, rev, err := paper_service.ResolveReference(ctx, ref)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		perm, err := access_model.GetDoerRepoPermission(ctx, source, ctx.Doer)
		if err != nil {
			ctx.APIErrorAuto(err)
			return
		}
		if !perm.CanRead(unit_model.TypeCode) {
			ctx.APIErrorNotFound()
			return
		}
		ref.Paper = source.FullName()
		ref.Version = paper_service.FormatVersion(rev.Version)
		refs = []paper_service.Reference{ref}
	}
	repo, err := repo_service.CreateRepository(ctx, ctx.Doer, owner, repo_service.CreateRepoOptions{
		Name:             opt.Name,
		Description:      opt.Description,
		IssueLabels:      opt.IssueLabels,
		License:          opt.License,
		Readme:           opt.Readme,
		PaperTitle:       opt.PaperTitle,
		PaperReferences:  refs,
		IsPrivate:        opt.Private || setting.Repository.ForcePrivate,
		AutoInit:         opt.AutoInit,
		DefaultBranch:    opt.DefaultBranch,
		TrustModel:       repo_model.ToTrustModel(opt.TrustModel),
		ObjectFormatName: string(opt.ObjectFormatName),
	})
	if err != nil {
		ctx.APIErrorAuto(err)
		return
	}

	// reload repo from db to get a real state after creation
	repo, err = repo_model.GetRepositoryByID(ctx, repo.ID)
	if err != nil {
		ctx.APIErrorInternal(err)
	}

	ctx.JSON(http.StatusCreated, convert.ToRepo(ctx, repo, access_model.Permission{AccessMode: perm.AccessModeOwner}))
}

// Create one repository of mine
func Create(ctx *context.APIContext) {
	opt := web.GetForm[*api.CreateRepoOption](ctx)
	if ctx.Doer.IsOrganization() {
		// Shouldn't reach this condition, but just in case.
		ctx.APIError(http.StatusUnprocessableEntity, "not allowed creating repository for organization")
		return
	}
	CreateUserRepo(ctx, ctx.Doer, *opt)
}

// CreateOrgRepo create one repository of the organization
func CreateOrgRepo(ctx *context.APIContext) {
	opt := web.GetForm[*api.CreateRepoOption](ctx)
	orgName := ctx.PathParam("org")
	org := prepareDoerCreateRepoInOrg(ctx, orgName)
	if ctx.Written() {
		return
	}
	CreateUserRepo(ctx, org.AsUser(), *opt)
}

// prepareDoerCreateRepoInOrg checks that the doer can create a repository in the named organization
func prepareDoerCreateRepoInOrg(ctx *context.APIContext, orgName string) *organization.Organization {
	org, err := organization.GetOrgByName(ctx, orgName)
	if errors.Is(err, util.ErrNotExist) {
		ctx.APIErrorNotFound()
		return nil
	} else if err != nil {
		ctx.APIErrorInternal(err)
		return nil
	}

	if !organization.HasOrgOrUserVisible(ctx, org.AsUser(), ctx.Doer) {
		ctx.APIErrorNotFound()
		return nil
	}

	if !ctx.Doer.IsAdmin {
		canCreate, err := org.CanCreateOrgRepo(ctx, ctx.Doer.ID)
		if err != nil {
			ctx.APIErrorInternal(err)
			return nil
		}
		if !canCreate {
			ctx.APIError(http.StatusForbidden, "User is not allowed to create repositories in this organization.")
			return nil
		}
	}
	return org
}

// Get one repository
func Get(ctx *context.APIContext) {
	if err := ctx.Repo.Repository.LoadAttributes(ctx); err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	ctx.JSON(http.StatusOK, convert.ToRepo(ctx, ctx.Repo.Repository, ctx.Repo.Permission))
}

// Edit edit repository properties
func Edit(ctx *context.APIContext) {
	opts := *web.GetForm[*api.EditRepoOption](ctx)

	if err := updateBasicProperties(ctx, opts); err != nil {
		return
	}

	if err := updateRepoUnits(ctx, opts); err != nil {
		ctx.APIErrorAuto(err)
		return
	}

	if opts.Archived != nil {
		if err := updateRepoArchivedState(ctx, opts); err != nil {
			return
		}
	}

	repo, err := repo_model.GetRepositoryByID(ctx, ctx.Repo.Repository.ID)
	if err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	ctx.JSON(http.StatusOK, convert.ToRepo(ctx, repo, ctx.Repo.Permission))
}

// updateBasicProperties updates the basic properties of a repo: Name, Description, Website and Visibility
func updateBasicProperties(ctx *context.APIContext, opts api.EditRepoOption) error {
	owner := ctx.Repo.Owner
	repo := ctx.Repo.Repository
	newRepoName := repo.Name
	if opts.Name != nil {
		newRepoName = *opts.Name
	}
	// Check if repository name has been changed and not just a case change
	if !strings.EqualFold(repo.LowerName, newRepoName) {
		if err := repo_service.ChangeRepositoryName(ctx, ctx.Doer, repo, newRepoName); err != nil {
			switch {
			case repo_model.IsErrRepoAlreadyExist(err):
				ctx.APIError(http.StatusUnprocessableEntity, err.Error())
			case db.IsErrNameReserved(err):
				ctx.APIError(http.StatusUnprocessableEntity, err.Error())
			case db.IsErrNamePatternNotAllowed(err):
				ctx.APIError(http.StatusUnprocessableEntity, err.Error())
			default:
				ctx.APIError(http.StatusUnprocessableEntity, fmt.Sprintf("ChangeRepositoryName: %v", err))
			}
			return err
		}

		log.Trace("Repository name changed: %s/%s -> %s", ctx.Repo.Owner.Name, repo.Name, newRepoName)
	}
	// Update the name in the repo object for the response
	repo.Name = newRepoName
	repo.LowerName = strings.ToLower(newRepoName)

	if opts.Description != nil {
		repo.Description = *opts.Description
	}

	if opts.Website != nil {
		repo.Website = *opts.Website
	}

	visibilityChanged := false
	if opts.Private != nil {
		visibilityChanged = repo.IsPrivate != *opts.Private
		// when ForcePrivate enabled, you could change public repo to private, but only admin users can change private to public
		if visibilityChanged && setting.Repository.ForcePrivate && !*opts.Private && !ctx.Doer.IsAdmin {
			err := errors.New("cannot change private repository to public")
			ctx.APIError(http.StatusUnprocessableEntity, err.Error())
			return err
		}

		repo.IsPrivate = *opts.Private
	}

	if ctx.Repo.GitRepo == nil && !repo.IsEmpty {
		var err error
		ctx.Repo.GitRepo, err = git.RepositoryFromRequestContextOrOpen(ctx, repo)
		if err != nil {
			ctx.APIErrorInternal(err)
			return err
		}
	}

	// Default branch only updated if changed and exist or the repository is empty
	updateRepoLicense := false
	if opts.DefaultBranch != nil && repo.DefaultBranch != *opts.DefaultBranch && (repo.IsEmpty || git.IsBranchExist(ctx, ctx.Repo.Repository, *opts.DefaultBranch)) {
		repo.DefaultBranch = *opts.DefaultBranch
		if !repo.IsEmpty {
			if err := git.SetDefaultBranch(ctx, repo, repo.DefaultBranch); err != nil {
				ctx.APIErrorInternal(err)
				return err
			}
			updateRepoLicense = true
		}
	}

	if err := repo_service.UpdateRepository(ctx, repo, visibilityChanged); err != nil {
		ctx.APIErrorInternal(err)
		return err
	}

	if updateRepoLicense {
		if err := repo_service.AddRepoToLicenseUpdaterQueue(&repo_service.LicenseUpdaterOptions{
			RepoID: ctx.Repo.Repository.ID,
		}); err != nil {
			ctx.APIErrorInternal(err)
			return err
		}
	}

	log.Trace("Repository basic settings updated: %s/%s", owner.Name, repo.Name)
	return nil
}

// updateRepoUnits updates repo units: Issue settings, PR settings
func updateRepoUnits(ctx *context.APIContext, opts api.EditRepoOption) error {
	repo := ctx.Repo.Repository

	var units []repo_model.RepoUnit
	var deleteUnitTypes []unit_model.Type

	if opts.HasIssues != nil && *opts.HasIssues {
		if opts.ExternalTracker != nil && !unit_model.TypeExternalTracker.UnitGlobalDisabled() {
			if (opts.InternalTracker == nil || opts.ExternalTracker.ExternalTrackerURL != "") && !validation.IsValidURL(opts.ExternalTracker.ExternalTrackerURL) {
				return util.ErrorWrap(util.ErrUnprocessableContent, "external tracker URL not valid")
			}
			if opts.InternalTracker != nil && (opts.ExternalTracker.ExternalTrackerStyle == "" || opts.ExternalTracker.ExternalTrackerStyle == markup.IssueNameStyleNumeric) {
				return util.ErrorWrap(util.ErrUnprocessableContent, "external tracker style Numeric is only used for internal tracker")
			}
			if opts.ExternalTracker.ExternalTrackerFormat != "" && !validation.IsValidExternalTrackerURLFormat(opts.ExternalTracker.ExternalTrackerFormat) {
				return util.ErrorWrap(util.ErrUnprocessableContent, "External tracker URL format not valid")
			}

			units = append(units, repo_model.RepoUnit{
				RepoID: repo.ID,
				Type:   unit_model.TypeExternalTracker,
				Config: &repo_model.ExternalTrackerConfig{
					ExternalTrackerURL:           opts.ExternalTracker.ExternalTrackerURL,
					ExternalTrackerFormat:        opts.ExternalTracker.ExternalTrackerFormat,
					ExternalTrackerStyle:         opts.ExternalTracker.ExternalTrackerStyle,
					ExternalTrackerRegexpPattern: opts.ExternalTracker.ExternalTrackerRegexpPattern,
				},
			})
		} else {
			deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeExternalTracker)
		}

		if (opts.ExternalTracker == nil || opts.InternalTracker != nil) && !unit_model.TypeIssues.UnitGlobalDisabled() {
			// Default to built-in tracker
			unit, err := repo.GetUnit(ctx, unit_model.TypeIssues)
			if err != nil && !errors.Is(err, util.ErrNotExist) {
				return err
			}
			config := repo_model.DefaultIssuesConfig()
			if err == nil {
				config = unit.IssuesConfig()
			}
			if opts.InternalTracker != nil {
				config.CreationRestriction = optional.FromPtr(opts.InternalTracker.CreationRestriction).ValueOrDefault(config.CreationRestriction)
			}
			units = append(units, repo_model.RepoUnit{RepoID: repo.ID, Type: unit_model.TypeIssues, Config: config})
		} else {
			deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeIssues)
		}
	}
	if opts.HasIssues != nil && !*opts.HasIssues {
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeExternalTracker)
		deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeIssues)
	}

	if opts.HasCode != nil && !unit_model.TypeCode.UnitGlobalDisabled() {
		if *opts.HasCode {
			codeCfg := &repo_model.CodeConfig{}
			if unit, err := repo.GetUnit(ctx, unit_model.TypeCode); err == nil {
				codeCfg = unit.CodeConfig()
			}
			units = append(units, repo_model.RepoUnit{
				RepoID: repo.ID,
				Type:   unit_model.TypeCode,
				Config: codeCfg,
			})
		} else {
			deleteUnitTypes = append(deleteUnitTypes, unit_model.TypeCode)
		}
	}

	if !unit_model.TypePullRequests.UnitGlobalDisabled() {
		mustDeletePullRequestUnit := opts.HasPullRequests != nil && !*opts.HasPullRequests
		mustInsertPullRequestUnit := opts.HasPullRequests != nil && *opts.HasPullRequests
		if mustDeletePullRequestUnit {
			deleteUnitTypes = append(deleteUnitTypes, unit_model.TypePullRequests)
		} else {
			// We do allow setting individual PR settings through the API,
			// so we get the config settings and then set them if those settings were provided in the opts.
			unit, err := repo.GetUnit(ctx, unit_model.TypePullRequests)
			if err != nil && !errors.Is(err, util.ErrNotExist) {
				return err
			}
			if unit == nil {
				// Unit doesn't exist yet but is being enabled, create with defaults
				unit = new(repo_model.DefaultPullRequestsUnit(repo.ID))
			}

			changed := new(false)
			config := unit.PullRequestsConfig()
			optional.AssignPtrValue(changed, &config.IgnoreWhitespaceConflicts, opts.IgnoreWhitespaceConflicts)
			optional.AssignPtrValue(changed, &config.AllowMerge, opts.AllowMerge)
			optional.AssignPtrValue(changed, &config.AllowRebase, opts.AllowRebase)
			optional.AssignPtrValue(changed, &config.AllowRebaseMerge, opts.AllowRebaseMerge)
			optional.AssignPtrValue(changed, &config.AllowSquash, opts.AllowSquash)
			optional.AssignPtrValue(changed, &config.AllowFastForwardOnly, opts.AllowFastForwardOnly)
			optional.AssignPtrValue(changed, &config.AllowManualMerge, opts.AllowManualMerge)
			optional.AssignPtrValue(changed, &config.AutodetectManualMerge, opts.AutodetectManualMerge)
			optional.AssignPtrValue(changed, &config.AllowMergeUpdate, opts.AllowMergeUpdate)
			optional.AssignPtrValue(changed, &config.AllowRebaseUpdate, opts.AllowRebaseUpdate)
			optional.AssignPtrValue(changed, &config.DefaultDeleteBranchAfterMerge, opts.DefaultDeleteBranchAfterMerge)
			optional.AssignPtrValue(changed, &config.DefaultAllowMaintainerEdit, opts.DefaultAllowMaintainerEdit)
			optional.AssignPtrValue(changed, &config.CreationRestriction, opts.PullRequestsCreationRestriction)
			optional.AssignPtrString(changed, &config.DefaultMergeStyle, opts.DefaultMergeStyle)
			optional.AssignPtrString(changed, &config.DefaultUpdateStyle, opts.DefaultUpdateStyle)
			optional.AssignPtrString(changed, &config.DefaultSquashMergeMessage, opts.SquashMergeCommitMessage)
			if opts.SquashMergeCommitMessage != nil && !config.DefaultSquashMergeMessage.IsValid() {
				return util.NewInvalidArgumentErrorf("invalid squash_merge_commit_message: %s", config.DefaultSquashMergeMessage)
			}
			// only validate update-style fields when the caller is actually changing one of them,
			// so unrelated PATCH calls don't reject historical configs.
			if opts.AllowMergeUpdate != nil || opts.AllowRebaseUpdate != nil || opts.DefaultUpdateStyle != nil {
				if err := config.ValidateUpdateSettings(); err != nil {
					return err
				}
			}
			if *changed || mustInsertPullRequestUnit {
				units = append(units, repo_model.RepoUnit{
					RepoID: repo.ID,
					Type:   unit_model.TypePullRequests,
					Config: config,
				})
			}
		}
	}

	if len(units)+len(deleteUnitTypes) > 0 {
		if err := repo_service.UpdateRepositoryUnits(ctx, repo, units, deleteUnitTypes); err != nil {
			return err
		}
	}
	return nil
}

// updateRepoArchivedState updates repo's archive state
func updateRepoArchivedState(ctx *context.APIContext, opts api.EditRepoOption) error {
	repo := ctx.Repo.Repository
	// archive / un-archive
	if opts.Archived != nil {
		if repo.IsMirror {
			err := errors.New("repo is a mirror, cannot archive/un-archive")
			ctx.APIError(http.StatusUnprocessableEntity, err.Error())
			return err
		}
		if *opts.Archived == repo.IsArchived {
			return nil
		}
		if *opts.Archived {
			if err := repo_model.SetArchiveRepoState(ctx, repo, *opts.Archived); err != nil {
				log.Error("Tried to archive a repo: %s", err)
				ctx.APIErrorInternal(err)
				return err
			}
			log.Trace("Repository was archived: %s/%s", ctx.Repo.Owner.Name, repo.Name)
		} else {
			if err := repo_model.SetArchiveRepoState(ctx, repo, *opts.Archived); err != nil {
				log.Error("Tried to un-archive a repo: %s", err)
				ctx.APIErrorInternal(err)
				return err
			}
			log.Trace("Repository was un-archived: %s/%s", ctx.Repo.Owner.Name, repo.Name)
		}
	}
	return nil
}

// Delete one repository
func Delete(ctx *context.APIContext) {
	owner := ctx.Repo.Owner
	repo := ctx.Repo.Repository

	if ctx.Repo.GitRepo != nil {
		ctx.Repo.GitRepo.Close()
	}

	if err := repo_service.DeleteRepository(ctx, ctx.Doer, repo, true); err != nil {
		ctx.APIErrorInternal(err)
		return
	}

	log.Trace("Repository deleted: %s/%s", owner.Name, repo.Name)
	ctx.Status(http.StatusNoContent)
}
