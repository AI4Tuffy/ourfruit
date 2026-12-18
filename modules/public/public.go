// Copyright 2016 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package public

import (
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/assetfs"
	"github.com/AI4Tuffy/ourfruit/modules/httpcache"
	"github.com/AI4Tuffy/ourfruit/modules/log"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	public_embed "github.com/AI4Tuffy/ourfruit/public"

	"github.com/go-chi/cors"
)

func CustomAssets() *assetfs.Layer {
	return assetfs.Local("custom", setting.CustomPath, "public")
}

func BuiltinAssets() *assetfs.Layer {
	return assetfs.Embedded("builtin", public_embed.Files)
}

func AssetFS() *assetfs.LayeredFS {
	return assetfs.Layered(CustomAssets(), BuiltinAssets())
}

func AssetsCors() func(next http.Handler) http.Handler {
	// static assets need to be served for external renders (sandboxed)
	return cors.Handler(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"HEAD", "GET"},
		MaxAge:         3600 * 24,
	})
}

// FileHandlerFunc implements the static handler for serving files in "public" assets
func FileHandlerFunc() http.HandlerFunc {
	assetFS := AssetFS()
	return func(resp http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			resp.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		handleRequest(resp, req, http.FS(assetFS), req.URL.Path)
	}
}

// setWellKnownContentType will set the Content-Type if the file is a well-known type.
// See the comments of DetectWellKnownMimeType
func setWellKnownContentType(w http.ResponseWriter, file string) {
	mimeType := DetectWellKnownMimeType(path.Ext(file))
	if mimeType != "" {
		w.Header().Set("Content-Type", mimeType)
	}
}

func handleRequest(w http.ResponseWriter, req *http.Request, fs http.FileSystem, file string) {
	// actually, fs (http.FileSystem) is designed to be a safe interface, relative paths won't bypass its parent directory, it's also fine to do a clean here
	f, err := fs.Open(util.PathJoinRelX(file))
	if err != nil {
		if os.IsNotExist(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		log.Error("[Static] Open %q failed: %v", file, err)
		return
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		log.Error("[Static] %q exists, but fails to open: %v", file, err)
		return
	}

	// need to serve index file? (no at the moment)
	if fi.IsDir() {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	setWellKnownContentType(w, fi.Name())
	if IsHashedAsset(strings.TrimPrefix(util.PathJoinRelX(file), "assets/")) {
		// revalidating these on every navigation makes the fonts miss the first paint, in dev mode too
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		httpcache.SetCacheControlInHeader(w.Header(), httpcache.CacheControlForPublicStatic())
	}
	modTime := fi.ModTime()
	if modTime.IsZero() {
		modTime = assetfs.GetExecutableModTime()
	}
	http.ServeContent(w, req, fi.Name(), modTime, f)
}
