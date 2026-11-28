// Copyright 2020 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package context

import (
	"github.com/AI4Tuffy/ourfruit/modules/imagecaptcha"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/templates"
)

const (
	imageCaptchaIDField     = "captcha_id"
	imageCaptchaAnswerField = "captcha"
)

// VerifyCaptcha returns whether the captcha is solved or disabled, otherwise it renders tpl with an error
func VerifyCaptcha(ctx *Context, tpl templates.TplName, form any) bool {
	if !setting.Service.EnableCaptcha {
		return true
	}

	if !imagecaptcha.Verify(ctx.FormString(imageCaptchaIDField), ctx.FormString(imageCaptchaAnswerField)) {
		ctx.Data["Err_Captcha"] = true
		ctx.RenderWithErrDeprecated(ctx.Tr("form.captcha_incorrect"), tpl, form)
		return false
	}
	return true
}
