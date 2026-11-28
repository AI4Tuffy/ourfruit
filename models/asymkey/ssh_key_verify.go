// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package asymkey

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/models/db"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/base"
	"github.com/AI4Tuffy/ourfruit/modules/log"

	"github.com/42wim/sshsig"
)

// VerifySSHKey marks a SSH key as verified
func VerifySSHKey(ctx context.Context, ownerID int64, fingerprint, token, signature string) (string, error) {
	return db.WithTx2(ctx, func(ctx context.Context) (string, error) {
		key := new(PublicKey)

		has, err := db.GetEngine(ctx).Where("owner_id = ? AND fingerprint = ?", ownerID, fingerprint).Get(key)
		if err != nil {
			return "", err
		} else if !has {
			return "", ErrKeyNotExist{}
		}

		err = sshsig.Verify(strings.NewReader(token), []byte(signature), []byte(key.Content), "gitea")
		if err != nil {
			// edge case for Windows based shells that will add CR LF if piped to ssh-keygen command
			// see https://github.com/PowerShell/PowerShell/issues/5974
			if sshsig.Verify(strings.NewReader(token+"\r\n"), []byte(signature), []byte(key.Content), "gitea") != nil {
				log.Debug("VerifySSHKey sshsig.Verify failed: %v", err)
				return "", ErrSSHInvalidTokenSignature{
					Fingerprint: key.Fingerprint,
				}
			}
		}

		key.Verified = true
		if _, err := db.GetEngine(ctx).ID(key.ID).Cols("verified").Update(key); err != nil {
			return "", err
		}

		return key.Fingerprint, nil
	})
}

// VerificationToken returns token for the user that will be valid in minutes (time)
func VerificationToken(user *user_model.User, minutes int) string {
	return base.EncodeSha256(
		time.Now().Truncate(1*time.Minute).Add(time.Duration(minutes)*time.Minute).Format(
			time.RFC1123Z) + ":" +
			user.CreatedUnix.Format(time.RFC1123Z) + ":" +
			user.Name + ":" +
			user.Email + ":" +
			strconv.FormatInt(user.ID, 10))
}
