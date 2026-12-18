// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
)

// ResetGeneratedAvatars forgets the generated avatars, the next page showing one draws it again.
func ResetGeneratedAvatars(_ context.Context, x base.EngineMigration) error {
	type User struct {
		ID              int64
		Name            string
		Email           string
		Avatar          string
		UseCustomAvatar bool
	}
	if _, err := x.Table("user").Where("use_custom_avatar = ?", false).Cols("avatar").Update(&User{}); err != nil {
		return err
	}

	// Organizations are created with a generated avatar marked as custom, only its file name tells them apart.
	// One that was renamed since then no longer matches and keeps the old drawing.
	var users []User
	if err := x.Table("user").Where("use_custom_avatar = ? AND avatar <> ''", true).Cols("id", "name", "email", "avatar").Find(&users); err != nil {
		return err
	}
	for _, u := range users {
		seed := u.Email
		if seed == "" {
			seed = u.Name
		}
		sum := sha256.Sum256(fmt.Appendf(nil, "%d-%s", u.ID, seed))
		if u.Avatar != hex.EncodeToString(sum[:]) {
			continue
		}
		if _, err := x.Table("user").Where("id = ?", u.ID).Cols("avatar").Update(&User{}); err != nil {
			return err
		}
	}
	return nil
}
