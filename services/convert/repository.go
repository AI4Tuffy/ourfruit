// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package convert

import (
	"context"

	git_model "github.com/AI4Tuffy/ourfruit/models/git"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	"github.com/AI4Tuffy/ourfruit/models/perm"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	unit_model "github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

// ToRepo converts a Repository to api.Repository
func ToRepo(ctx context.Context, repo *repo_model.Repository, permissionInRepo access_model.Permission) *api.Repository {
	if !permissionInRepo.HasUnits() && permissionInRepo.AccessMode > perm.AccessModeNone {
		// If units is empty, it means that it's a hard-coded permission, like access_model.Permission{AccessMode: perm.AccessModeAdmin}
		// So we need to load units for the repo, otherwise UnitAccessMode will just return perm.AccessModeNone.
		// TODO: this logic is still not right (because unit modes are not correctly prepared)
		//   the caller should prepare a proper "permission" before calling this function.
		_ = repo.LoadUnits(ctx) // the error is not important, so ignore it
		permissionInRepo.SetUnitsWithDefaultAccessMode(repo.Units, permissionInRepo.AccessMode)
	}

	// TODO: ideally we should pass "doer" into "ToRepo" to make CloneLink could generate user-related links
	// And passing "doer" in will also fix other FIXMEs in this file.
	cloneLink := repo.CloneLinkGeneral(ctx) // no doer at the moment
	permission := &api.Permission{
		Admin: permissionInRepo.AccessMode >= perm.AccessModeAdmin,
		Push:  permissionInRepo.UnitAccessMode(unit_model.TypeCode) >= perm.AccessModeWrite,
		Pull:  permissionInRepo.UnitAccessMode(unit_model.TypeCode) >= perm.AccessModeRead,
	}
	// check enabled/disabled units
	hasIssues := false
	issuesCreationRestriction := repo_model.CreationRestrictionReader
	var externalTracker *api.ExternalTracker
	var internalTracker *api.InternalTracker
	if unit, err := repo.GetUnit(ctx, unit_model.TypeIssues); err == nil {
		config := unit.IssuesConfig()
		hasIssues = true
		issuesCreationRestriction = config.CreationRestriction
		internalTracker = &api.InternalTracker{
			CreationRestriction: new(config.CreationRestriction),
		}
	} else if unit, err := repo.GetUnit(ctx, unit_model.TypeExternalTracker); err == nil {
		config := unit.ExternalTrackerConfig()
		hasIssues = true
		externalTracker = &api.ExternalTracker{
			ExternalTrackerURL:           config.ExternalTrackerURL,
			ExternalTrackerFormat:        config.ExternalTrackerFormat,
			ExternalTrackerStyle:         config.ExternalTrackerStyle,
			ExternalTrackerRegexpPattern: config.ExternalTrackerRegexpPattern,
		}
	}
	hasPullRequests := false
	ignoreWhitespaceConflicts := false
	allowMerge := false
	allowRebase := false
	allowRebaseMerge := false
	allowSquash := false
	allowFastForwardOnly := false
	allowMergeUpdate := false
	allowRebaseUpdate := false
	allowManualMerge := true
	autodetectManualMerge := false
	defaultDeleteBranchAfterMerge := false
	defaultMergeStyle := repo_model.MergeStyleMerge
	defaultUpdateStyle := repo_model.UpdateStyleMerge
	defaultSquashMergeMessage := repo_model.DefaultPullRequestsConfig().DefaultSquashMergeMessage
	defaultAllowMaintainerEdit := false
	defaultTargetBranch := ""
	pullRequestsCreationRestriction := repo_model.CreationRestrictionReader
	if unit, err := repo.GetUnit(ctx, unit_model.TypePullRequests); err == nil {
		config := unit.PullRequestsConfig()
		hasPullRequests = true
		ignoreWhitespaceConflicts = config.IgnoreWhitespaceConflicts
		allowMerge = config.AllowMerge
		allowRebase = config.AllowRebase
		allowRebaseMerge = config.AllowRebaseMerge
		allowSquash = config.AllowSquash
		allowFastForwardOnly = config.AllowFastForwardOnly
		allowMergeUpdate = config.AllowMergeUpdate
		allowRebaseUpdate = config.AllowRebaseUpdate
		allowManualMerge = config.AllowManualMerge
		autodetectManualMerge = config.AutodetectManualMerge
		defaultDeleteBranchAfterMerge = config.DefaultDeleteBranchAfterMerge
		defaultMergeStyle = config.DefaultMergeStyle
		defaultUpdateStyle = config.DefaultUpdateStyle
		defaultSquashMergeMessage = config.DefaultSquashMergeMessage
		defaultAllowMaintainerEdit = config.DefaultAllowMaintainerEdit
		defaultTargetBranch = config.DefaultTargetBranch
		pullRequestsCreationRestriction = config.CreationRestriction
	}

	hasCode := repo.UnitEnabled(ctx, unit_model.TypeCode)

	if err := repo.LoadOwner(ctx); err != nil {
		return nil
	}

	numReleases, _ := paper_model.CountPaperRevisions(ctx, &paper_model.FindRevisionsOptions{
		RepoID: repo.ID,
	})

	branchCount, err := git_model.CountBranches(ctx, repo.ID, false)
	if err != nil {
		log.Error("CountBranches [%d]: %v", repo.ID, err)
	}

	var transfer *api.RepoTransfer
	if repo.Status == repo_model.RepositoryPendingTransfer {
		t, err := repo_model.GetPendingRepositoryTransfer(ctx, repo)
		if err != nil && !repo_model.IsErrNoPendingTransfer(err) {
			log.Warn("GetPendingRepositoryTransfer: %v", err)
		} else {
			if err := t.LoadAttributes(ctx); err != nil {
				log.Warn("LoadAttributes of RepoTransfer: %v", err)
			} else {
				transfer = ToRepoTransfer(ctx, t)
			}
		}
	}

	repoLicenses, err := repo_model.GetRepoLicenses(ctx, repo)
	if err != nil {
		return nil
	}

	repoAPIURL := repo.APIURL()

	return &api.Repository{
		ID:                              repo.ID,
		Owner:                           ToUserWithAccessMode(ctx, repo.Owner, permissionInRepo.AccessMode),
		Name:                            repo.Name,
		FullName:                        repo.FullName(),
		Description:                     repo.Description,
		Private:                         repo.IsPrivate,
		Empty:                           repo.IsEmpty,
		Archived:                        repo.IsArchived,
		Size:                            int(repo.Size / 1024),
		Mirror:                          repo.IsMirror,
		HTMLURL:                         repo.HTMLURL(ctx),
		URL:                             repoAPIURL,
		SSHURL:                          cloneLink.SSH,
		CloneURL:                        cloneLink.HTTPS,
		OriginalURL:                     repo.SanitizedOriginalURL(),
		Website:                         repo.Website,
		Stars:                           repo.NumStars,
		Watchers:                        repo.NumWatches,
		BranchCount:                     int(branchCount),
		OpenIssues:                      repo.NumOpenIssues,
		OpenPulls:                       repo.NumOpenPulls,
		Releases:                        int(numReleases),
		DefaultBranch:                   repo.DefaultBranch,
		Created:                         repo.CreatedUnix.AsTime(),
		Updated:                         repo.UpdatedUnix.AsTime(),
		ArchivedAt:                      repo.ArchivedUnix.AsTime(),
		Permissions:                     permission,
		HasCode:                         hasCode,
		HasIssues:                       hasIssues,
		IssuesCreationRestriction:       issuesCreationRestriction,
		ExternalTracker:                 externalTracker,
		InternalTracker:                 internalTracker,
		HasReleases:                     false,
		HasPullRequests:                 hasPullRequests,
		IgnoreWhitespaceConflicts:       ignoreWhitespaceConflicts,
		AllowMerge:                      allowMerge,
		AllowRebase:                     allowRebase,
		AllowRebaseMerge:                allowRebaseMerge,
		AllowSquash:                     allowSquash,
		AllowFastForwardOnly:            allowFastForwardOnly,
		AllowMergeUpdate:                allowMergeUpdate,
		AllowRebaseUpdate:               allowRebaseUpdate,
		AllowManualMerge:                allowManualMerge,
		AutodetectManualMerge:           autodetectManualMerge,
		DefaultDeleteBranchAfterMerge:   defaultDeleteBranchAfterMerge,
		DefaultMergeStyle:               string(defaultMergeStyle),
		DefaultUpdateStyle:              string(defaultUpdateStyle),
		SquashMergeCommitMessage:        string(defaultSquashMergeMessage),
		DefaultAllowMaintainerEdit:      defaultAllowMaintainerEdit,
		DefaultTargetBranch:             defaultTargetBranch,
		PullRequestsCreationRestriction: pullRequestsCreationRestriction,
		AvatarURL:                       repo.AvatarLink(ctx),
		Internal:                        !repo.IsPrivate && repo.Owner.Visibility == api.VisibleTypePrivate,
		RepoTransfer:                    transfer,
		Topics:                          util.SliceNilAsEmpty(repo.Topics),
		ObjectFormatName:                api.ObjectFormatName(repo.ObjectFormatName),
		Licenses:                        util.SliceNilAsEmpty(repoLicenses.StringList()),
	}
}

// ToRepoTransfer convert a models.RepoTransfer to a structs.RepeTransfer
func ToRepoTransfer(ctx context.Context, t *repo_model.RepoTransfer) *api.RepoTransfer {
	teams, _ := ToTeams(ctx, t.Teams, false)

	return &api.RepoTransfer{
		Doer:      ToUser(ctx, t.Doer, nil),
		Recipient: ToUser(ctx, t.Recipient, nil),
		Teams:     teams,
	}
}
