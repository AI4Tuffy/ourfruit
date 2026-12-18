// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/markup/latex"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/paper"
)

func ImportManuscript(ctx *context.Context) {
	fail := func(code int, key string) {
		ctx.JSON(code, map[string]string{"errorMessage": ctx.Locale.TrString(key)})
	}
	contentType, _, err := mime.ParseMediaType(ctx.Req.Header.Get("Content-Type"))
	if err != nil || contentType != "application/octet-stream" {
		fail(http.StatusBadRequest, "repo.paper.import_invalid")
		return
	}
	if ctx.Req.ContentLength > paper.ManuscriptImportMaxSize {
		fail(http.StatusRequestEntityTooLarge, "repo.paper.import_too_large")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(ctx.Resp, ctx.Req.Body, paper.ManuscriptImportMaxSize))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		fail(http.StatusRequestEntityTooLarge, "repo.paper.import_too_large")
		return
	}
	if err != nil {
		fail(http.StatusBadRequest, "repo.paper.import_invalid")
		return
	}
	format := strings.ToLower(ctx.Req.URL.Query().Get("format"))
	body, err := paper.ImportManuscript(format, data)
	switch {
	case errors.Is(err, paper.ErrManuscriptImportTooLarge):
		fail(http.StatusRequestEntityTooLarge, "repo.paper.import_too_large")
	case errors.Is(err, paper.ErrManuscriptImportEmpty):
		fail(http.StatusBadRequest, "repo.paper.import_empty")
	case err != nil:
		fail(http.StatusBadRequest, "repo.paper.import_invalid")
	case format == "tex":
		title, authors, abstract := latex.Details(body)
		ctx.JSON(http.StatusOK, map[string]any{"body": body, "title": title, "authors": authors, "abstract": abstract})
	default:
		ctx.JSON(http.StatusOK, map[string]string{"body": body})
	}
}
