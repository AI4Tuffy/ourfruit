// Copyright 2022 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package user

import (
	"context"
	"strings"
)

const (
	GhostUserID   int64 = -1
	GhostUserName       = "Ghost"
)

// NewGhostUser creates and returns a fake user for someone has deleted their account.
func NewGhostUser() *User {
	return &User{
		ID:        GhostUserID,
		Name:      GhostUserName,
		LowerName: strings.ToLower(GhostUserName),
	}
}

// IsGhost check if user is fake user for a deleted account
func (u *User) IsGhost() bool {
	if u == nil {
		return false
	}
	return u.ID == GhostUserID && u.Name == GhostUserName
}

func GetSystemUserByName(name string) *User {
	lowerName := strings.ToLower(name)
	uid := globalVars().systemUserLowerNameIdMap[lowerName]
	return GetSystemUserByID(uid)
}

func GetSystemUserByID(uid int64) *User {
	if fn := globalVars().systemUserNewFuncs[uid]; fn != nil {
		return fn()
	}
	return nil
}

func GetDoerPermissionUser(ctx context.Context, id int64, extDoerData string) (u *User, err error) {
	switch {
	case id > 0:
		if u, err = GetUserByID(ctx, id); err != nil || extDoerData == "" {
			return u, err
		}
		u.ExtDoerData = &extDoerToken{}
	default:
		// other system users are not real doers for the permission system
		return nil, ErrUserNotExist{UID: id}
	}
	return u, u.ExtDoerData.DecodeFromString(extDoerData)
}
