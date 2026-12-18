// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package middleware

import (
	"context"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/public"
	"github.com/AI4Tuffy/ourfruit/modules/reqctx"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
)

const (
	ContextDataKeySignedUser = "SignedUser"
)

func GetContextData(c context.Context) reqctx.ContextData {
	if rc := reqctx.GetRequestDataStore(c); rc != nil {
		return rc.GetData()
	}
	return nil
}

func CommonTemplateContextData() reqctx.ContextData {
	return reqctx.ContextData{
		"PageTitleCommon": setting.AppName,

		"ShowRegistrationButton":        setting.Service.ShowRegistrationButton,
		"ShowFooterVersion":             setting.Other.ShowFooterVersion,
		"DisableDownloadSourceArchives": setting.Repository.DisableDownloadSourceArchives,

		"UsersPageIsDisabled":         setting.Service.Explore.DisableUsersPage,
		"OrganizationsPageIsDisabled": setting.Service.Explore.DisableOrganizationsPage,

		"PageStartTime": time.Now(),

		"RunModeIsProd": setting.IsProd,
		"ViteModeIsDev": public.IsViteDevMode(),
	}
}
