// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package user

import (
	"errors"
	"net/url"

	"github.com/AI4Tuffy/ourfruit/models/db"
	"github.com/AI4Tuffy/ourfruit/models/organization"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/markdown"
	"github.com/AI4Tuffy/ourfruit/modules/optional"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

// prepareContextForProfileBigAvatar set the context for big avatar view on the profile page
func prepareContextForProfileBigAvatar(ctx *context.Context) {
	ctx.Data["IsFollowing"] = ctx.Doer != nil && user_model.IsFollowing(ctx, ctx.Doer.ID, ctx.ContextUser.ID)
	ctx.Data["ShowUserEmail"] = setting.UI.ShowUserEmail && ctx.ContextUser.Email != "" && ctx.IsSigned && !ctx.ContextUser.KeepEmailPrivate
	if setting.Service.UserLocationMapURL != "" {
		ctx.Data["ContextUserLocationMapURL"] = setting.Service.UserLocationMapURL + url.QueryEscape(ctx.ContextUser.Location)
	}
	if len(ctx.ContextUser.Description) != 0 {
		content, err := markdown.RenderString(markup.NewRenderContext(ctx).WithMetas(markup.ComposeSimpleDocumentMetas()), ctx.ContextUser.Description)
		if err != nil {
			ctx.ServerErrorAuto(err)
			return
		}
		ctx.Data["RenderedDescription"] = content
	}

	orgs, err := db.Find[organization.Organization](ctx, organization.FindOrgOptions{
		UserID:            ctx.ContextUser.ID,
		IncludeVisibility: organization.DoerViewOtherVisibility(ctx.Doer, ctx.ContextUser),
		ListOptions: db.ListOptions{
			Page: 1,
			// query one more result (without a separate counting) to see whether we need to add the "show more orgs" link
			PageSize: setting.UI.User.OrgPagingNum + 1,
		},
	})
	if err != nil {
		ctx.ServerErrorAuto(err)
		return
	}
	if len(orgs) > setting.UI.User.OrgPagingNum {
		orgs = orgs[:setting.UI.User.OrgPagingNum]
		ctx.Data["ShowMoreOrgs"] = true
	}
	ctx.Data["Orgs"] = orgs
	ctx.Data["HasOrgsVisible"] = organization.HasOrgsVisible(ctx, orgs, ctx.Doer)

	// in case the numbers are already provided by other functions, no need to query again (which is slow)
	if _, ok := ctx.Data["NumFollowers"]; !ok {
		_, ctx.Data["NumFollowers"], _ = user_model.GetUserFollowers(ctx, ctx.ContextUser, ctx.Doer, db.ListOptions{PageSize: 1, Page: 1})
	}
	if _, ok := ctx.Data["NumFollowing"]; !ok {
		_, ctx.Data["NumFollowing"], _ = user_model.GetUserFollowing(ctx, ctx.ContextUser, ctx.Doer, db.ListOptions{PageSize: 1, Page: 1})
	}

	if err := prepareProfilePapers(ctx); err != nil {
		ctx.ServerErrorAuto(err)
		return
	}

	if ctx.Doer != nil {
		ctx.Data["UserBlocking"], err = user_model.GetBlocking(ctx, ctx.Doer.ID, ctx.ContextUser.ID)
		if err != nil && !errors.Is(err, util.ErrNotExist) {
			ctx.ServerErrorAuto(err)
		}
	}
}

// prepareProfilePapers loads the publication record shown next to the user's name.
func prepareProfilePapers(ctx *context.Context) error {
	repos, published, err := repo_model.SearchRepository(ctx, repo_model.SearchRepoOptions{
		ListOptions:   db.ListOptions{Page: 1, PageSize: 5}, // one per fruit in user/profile_branch
		Actor:         ctx.Doer,
		OwnerID:       ctx.ContextUser.ID,
		Private:       ctx.IsSigned,
		Collaborate:   optional.Some(false),
		OrderBy:       repo_model.OrderByFlatMap["latestpublished"],
		PublishedOnly: true,
	})
	if err != nil {
		return err
	}
	ctx.Data["NumPublishedPapers"] = published
	ctx.Data["BranchPapers"] = repos
	if ctx.Data["BranchPaperMetadata"], err = paper_model.GetPaperMetadataByRepoIDs(ctx, repos.IDs()); err != nil {
		return err
	}

	cited, err := paper_model.FindMostCitedPapers(ctx, ctx.Doer, ctx.ContextUser.ID, 0)
	if err != nil {
		return err
	}
	var citations int64
	for _, row := range cited {
		citations += row.Count
	}
	ctx.Data["NumCitations"] = citations
	if ctx.Data["MostCitedPapers"], err = paper_model.LoadCitedPapers(ctx, cited[:min(len(cited), 5)]); err != nil {
		return err
	}

	_, ctx.Data["NumReports"], err = paper_model.FindUserVerifications(ctx, ctx.Doer, ctx.ContextUser.ID, db.ListOptions{Page: 1, PageSize: 1})
	return err
}

func FindOwnerProfileReadme(ctx *context.Context, doer *user_model.User, optProfileRepoName ...string) (profileDbRepo *repo_model.Repository, profileReadmeBlob *git.Blob) {
	profileRepoName := util.OptionalArg(optProfileRepoName, RepoNameProfile)
	profileDbRepo, err := repo_model.GetRepositoryByName(ctx, ctx.ContextUser.ID, profileRepoName)
	if err != nil {
		if !repo_model.IsErrRepoNotExist(err) {
			log.Error("FindOwnerProfileReadme failed to GetRepositoryByName: %v", err)
		}
		return nil, nil
	}

	perm, err := access_model.GetDoerRepoPermission(ctx, profileDbRepo, doer)
	if err != nil {
		log.Error("FindOwnerProfileReadme failed to GetRepositoryByName: %v", err)
		return nil, nil
	}
	if profileDbRepo.IsEmpty || !perm.CanRead(unit.TypeCode) {
		return nil, nil
	}

	profileGitRepo, err := git.RepositoryFromRequestContextOrOpen(ctx, profileDbRepo)
	if err != nil {
		log.Error("FindOwnerProfileReadme failed to OpenRepository: %v", err)
		return nil, nil
	}

	commit, err := profileGitRepo.GetBranchCommit(ctx, profileDbRepo.DefaultBranch)
	if err != nil {
		log.Error("FindOwnerProfileReadme failed to GetBranchCommit: %v", err)
		return nil, nil
	}

	profileReadmeBlob, _ = commit.GetBlobByPath(ctx, profileGitRepo, "README.md") // no need to handle this error
	return profileDbRepo, profileReadmeBlob
}

type PrepareOwnerHeaderResult struct {
	ProfilePublicRepo        *repo_model.Repository
	ProfilePublicReadmeBlob  *git.Blob
	ProfilePrivateRepo       *repo_model.Repository
	ProfilePrivateReadmeBlob *git.Blob
	HasOrgProfileReadme      bool
}

const (
	RepoNameProfilePrivate = ".profile-private"
	RepoNameProfile        = ".profile"
)

func RenderUserOrgHeader(ctx *context.Context) (result *PrepareOwnerHeaderResult, err error) {
	if err := loadHeaderCount(ctx); err != nil {
		return nil, err
	}

	result = &PrepareOwnerHeaderResult{}
	if ctx.ContextUser.IsOrganization() {
		result.ProfilePublicRepo, result.ProfilePublicReadmeBlob = FindOwnerProfileReadme(ctx, ctx.Doer)
		result.ProfilePrivateRepo, result.ProfilePrivateReadmeBlob = FindOwnerProfileReadme(ctx, ctx.Doer, RepoNameProfilePrivate)
		result.HasOrgProfileReadme = result.ProfilePublicReadmeBlob != nil || result.ProfilePrivateReadmeBlob != nil
		ctx.Data["HasOrgProfileReadme"] = result.HasOrgProfileReadme // many pages need it to show the "overview" tab
	} else {
		_, profileReadmeBlob := FindOwnerProfileReadme(ctx, ctx.Doer)
		ctx.Data["HasUserProfileReadme"] = profileReadmeBlob != nil
		prepareContextForProfileBigAvatar(ctx)
	}
	return result, nil
}

func loadHeaderCount(ctx *context.Context) error {
	repoCount, err := repo_model.CountRepository(ctx, repo_model.SearchRepoOptions{
		Actor:              ctx.Doer,
		OwnerID:            ctx.ContextUser.ID,
		Private:            ctx.IsSigned,
		Collaborate:        optional.Some(false),
		IncludeDescription: setting.UI.SearchRepoDescription,
	})
	if err != nil {
		return err
	}
	ctx.Data["RepoCount"] = repoCount

	return nil
}
