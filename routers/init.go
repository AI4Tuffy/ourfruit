// Copyright 2016 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package routers

import (
	"context"
	"net/http"
	"reflect"
	"runtime"

	"github.com/AI4Tuffy/ourfruit/models"
	authmodel "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/modules/cache"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/markup"
	"github.com/AI4Tuffy/ourfruit/modules/markup/external"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/ssh"
	"github.com/AI4Tuffy/ourfruit/modules/storage"
	"github.com/AI4Tuffy/ourfruit/modules/svg"
	"github.com/AI4Tuffy/ourfruit/modules/system"
	"github.com/AI4Tuffy/ourfruit/modules/translation"
	"github.com/AI4Tuffy/ourfruit/modules/web"
	"github.com/AI4Tuffy/ourfruit/modules/web/routing"
	apiv1 "github.com/AI4Tuffy/ourfruit/routers/api/v1"
	"github.com/AI4Tuffy/ourfruit/routers/common"
	"github.com/AI4Tuffy/ourfruit/routers/private"
	web_routers "github.com/AI4Tuffy/ourfruit/routers/web"
	asymkey_service "github.com/AI4Tuffy/ourfruit/services/asymkey"
	"github.com/AI4Tuffy/ourfruit/services/auth"
	"github.com/AI4Tuffy/ourfruit/services/auth/source/oauth2"
	"github.com/AI4Tuffy/ourfruit/services/automerge"
	"github.com/AI4Tuffy/ourfruit/services/cron"
	feed_service "github.com/AI4Tuffy/ourfruit/services/feed"
	gitproxy_service "github.com/AI4Tuffy/ourfruit/services/gitproxy"
	indexer_service "github.com/AI4Tuffy/ourfruit/services/indexer"
	"github.com/AI4Tuffy/ourfruit/services/mailer"
	mailer_incoming "github.com/AI4Tuffy/ourfruit/services/mailer/incoming"
	markup_service "github.com/AI4Tuffy/ourfruit/services/markup"
	"github.com/AI4Tuffy/ourfruit/services/oauth2_provider"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	pull_service "github.com/AI4Tuffy/ourfruit/services/pull"
	release_service "github.com/AI4Tuffy/ourfruit/services/release"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
	"github.com/AI4Tuffy/ourfruit/services/repository/archiver"
	"github.com/AI4Tuffy/ourfruit/services/uinotification"
	user_service "github.com/AI4Tuffy/ourfruit/services/user"
	"github.com/AI4Tuffy/ourfruit/services/webhook"
	websocket_service "github.com/AI4Tuffy/ourfruit/services/websocket"
)

func mustInit(fn func() error) {
	err := fn()
	if err != nil {
		ptr := reflect.ValueOf(fn).Pointer()
		fi := runtime.FuncForPC(ptr)
		log.Fatal("%s failed: %v", fi.Name(), err)
	}
}

func mustInitCtx(ctx context.Context, fn func(ctx context.Context) error) {
	err := fn(ctx)
	if err != nil {
		ptr := reflect.ValueOf(fn).Pointer()
		fi := runtime.FuncForPC(ptr)
		log.Fatal("%s(ctx) failed: %v", fi.Name(), err)
	}
}

func syncAppConfForGit(ctx context.Context) error {
	runtimeState := new(system.RuntimeState)
	if err := system.AppState.Get(ctx, runtimeState); err != nil {
		return err
	}

	updated := false
	if runtimeState.LastAppPath != setting.AppPath {
		log.Info("AppPath changed from '%s' to '%s'", runtimeState.LastAppPath, setting.AppPath)
		runtimeState.LastAppPath = setting.AppPath
		updated = true
	}
	if runtimeState.LastCustomConf != setting.CustomConf {
		log.Info("CustomConf changed from '%s' to '%s'", runtimeState.LastCustomConf, setting.CustomConf)
		runtimeState.LastCustomConf = setting.CustomConf
		updated = true
	}

	if updated {
		log.Info("re-sync repository hooks ...")
		mustInitCtx(ctx, repo_service.SyncRepositoryHooks)

		log.Info("re-write ssh public keys ...")
		mustInitCtx(ctx, asymkey_service.RewriteAllPublicKeys)

		return system.AppState.Set(ctx, runtimeState)
	}
	return nil
}

func InitWebInstallPage(ctx context.Context) {
	translation.InitLocales(ctx)
	setting.LoadSettingsForInstall()
	mustInit(svg.Init)
}

// InitWebInstalled is for the global configuration of an installed instance
func InitWebInstalled(ctx context.Context) {
	mustInit(git.InitFull)
	log.Info("Git version: %s (home: %s)", git.DefaultFeatures().VersionInfo(), gitcmd.HomeDir())
	if !git.DefaultFeatures().SupportHashSha256 {
		log.Warn("sha256 hash support is disabled - requires Git >= 2.42.")
	}

	// Setup i18n
	translation.InitLocales(ctx)

	setting.LoadSettings()
	mustInit(storage.Init)

	mailer.NewContext(ctx)
	mustInit(cache.Init)
	mustInit(feed_service.Init)
	mustInit(uinotification.Init)
	mustInitCtx(ctx, archiver.Init)

	external.RegisterRenderers()
	markup.Init(markup_service.FormalRenderHelperFuncs())

	mustInitCtx(ctx, common.InitDBEngine)
	log.Info("ORM engine initialization successful!")
	mustInit(system.Init)
	mustInitCtx(ctx, oauth2.Init)
	mustInitCtx(ctx, oauth2_provider.Init)
	mustInit(release_service.Init)
	mustInit(paper.Init)

	mustInitCtx(ctx, models.Init)
	mustInitCtx(ctx, authmodel.Init)
	mustInitCtx(ctx, repo_service.Init)

	// Booting long running goroutines.
	mustInitCtx(ctx, gitproxy_service.Run)
	mustInit(indexer_service.Init)

	mustInit(webhook.Init)
	mustInit(pull_service.Init)
	mustInitCtx(ctx, automerge.Init)
	mustInit(websocket_service.Init)
	mustInitCtx(ctx, mailer_incoming.Init)

	mustInitCtx(ctx, syncAppConfForGit)
	mustInitCtx(ctx, user_service.SyncForcedActivityVisibility)

	mustInit(ssh.Init)

	auth.Init()
	mustInit(svg.Init)

	mustInit(repo_service.InitLicenseClassifier)

	// Finally start up the cron
	cron.Init(ctx)
}

// NormalRoutes represents non install routes
func NormalRoutes() *web.Router {
	r := web.NewRouter()
	r.BeforeRouting(common.ProtocolMiddlewares()...)

	r.AfterRouting(common.MaintenanceModeHandler())

	r.Mount("/", web_routers.Routes())
	r.Mount("/api/v1", apiv1.Routes())
	r.Mount("/api/internal", private.Routes())

	r.Post("/-/fetch-redirect", common.FetchRedirectDelegate)

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		defer routing.RecordFuncInfo(req.Context(), routing.GetFuncInfo(http.NotFound, "GlobalNotFound"))()
		http.NotFound(w, req)
	})
	return r
}
