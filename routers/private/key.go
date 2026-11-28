// Copyright 2018 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package private

import (
	"net/http"

	asymkey_model "github.com/AI4Tuffy/ourfruit/models/asymkey"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

// UpdatePublicKeyInRepo updates the last-used time of a public key
func UpdatePublicKeyInRepo(ctx *context.PrivateContext) {
	keyID := ctx.PathParamInt64("id")
	if err := asymkey_model.UpdatePublicKeyUpdated(ctx, keyID); err != nil {
		ctx.PrivateInternalErrorf("%v", err)
		return
	}

	ctx.PlainText(http.StatusOK, "success")
}

func AuthorizedPublicKeyForSSH(ctx *context.PrivateContext) {
	content := ctx.FormString("content")
	publicKey, err := asymkey_model.SearchPublicKeyForSSH(ctx, content)
	if err != nil {
		ctx.PrivateInternalErrorf("%v", err)
		return
	}

	authorizedString, err := asymkey_model.AuthorizedStringForKey(publicKey)
	if err != nil {
		ctx.PrivateInternalErrorf("%v", err)
		return
	}
	ctx.PlainText(http.StatusOK, authorizedString)
}
