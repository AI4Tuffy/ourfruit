// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package structs

type PaperAuthor struct {
	Login    string `json:"login"`
	Name     string `json:"name"`
	Accepted bool   `json:"accepted"`
	Creator  bool   `json:"creator"`
}

type PaperAuthorOption struct {
	Action string `json:"action"`
	Login  string `json:"login,omitempty"`
}

type PaperInvitation struct {
	Repository string `json:"repository"`
}
