// Copyright 2017 The Gogs Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	asymkey_model "github.com/AI4Tuffy/ourfruit/models/asymkey"
	audit_model "github.com/AI4Tuffy/ourfruit/models/audit"
	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/perm"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/tests"

	"github.com/stretchr/testify/assert"
)

func TestCreateUserKey(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.Audit.RecordOutput, setting.AuditRecordOutputDatabase)()
	user := unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: "user1"})

	session := loginUser(t, "user1")
	token := url.QueryEscape(getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteUser))
	keyType := "ssh-rsa"
	keyContent := "AAAAB3NzaC1yc2EAAAADAQABAAABgQC4cn+iXnA4KvcQYSV88vGn0Yi91vG47t1P7okprVmhNTkipNRIHWr6WdCO4VDr/cvsRkuVJAsLO2enwjGWWueOO6BodiBgyAOZ/5t5nJNMCNuLGT5UIo/RI1b0WRQwxEZTRjt6mFNw6lH14wRd8ulsr9toSWBPMOGWoYs1PDeDL0JuTjL+tr1SZi/EyxCngpYszKdXllJEHyI79KQgeD0Vt3pTrkbNVTOEcCNqZePSVmUH8X8Vhugz3bnE0/iE9Pb5fkWO9c4AnM1FgI/8Bvp27Fw2ShryIXuR6kKvUqhVMTuOSDHwu6A8jLE5Owt3GAYugDpDYuwTVNGrHLXKpPzrGGPE/jPmaLCMZcsdkec95dYeU3zKODEm8UQZFhmJmDeWVJ36nGrGZHL4J5aTTaeFUJmmXDaJYiJ+K2/ioKgXqnXvltu0A9R8/LGy4nrTJRr4JMLuJFoUXvGm1gXQ70w2LSpk6yl71RNC0hCtsBe8BP8IhYCM0EP5jh7eCMQZNvM="
	rawKeyBody := api.CreateKeyOption{
		Title: "test-key",
		Key:   keyType + " " + keyContent,
	}
	req := NewRequestWithJSON(t, "POST", "/api/v1/user/keys", rawKeyBody).
		AddTokenAuth(token)
	resp := MakeRequest(t, req, http.StatusCreated)

	newPublicKey := DecodeJSON(t, resp, &api.PublicKey{})
	fingerprint, err := asymkey_model.CalcFingerprint(rawKeyBody.Key)
	assert.NoError(t, err)
	unittest.AssertExistsAndLoadBean(t, &asymkey_model.PublicKey{
		ID:          newPublicKey.ID,
		OwnerID:     user.ID,
		Name:        rawKeyBody.Title,
		Fingerprint: fingerprint,
		Mode:        perm.AccessModeWrite,
	})
	event := unittest.AssertExistsAndLoadBean(t, &audit_model.Event{Action: audit_model.UserKeySSHAdd, ScopeID: user.ID})
	assert.Equal(t, fingerprint, audit_model.DecodeMetadata(event.Metadata)["fingerprint"])

	// Search by fingerprint
	for _, url := range []string{
		"/api/v1/user/keys?fingerprint=" + newPublicKey.Fingerprint,
		fmt.Sprintf("/api/v1/users/%s/keys?fingerprint=%s", user.Name, newPublicKey.Fingerprint),
	} {
		req = NewRequest(t, "GET", url).AddTokenAuth(token)
		resp = MakeRequest(t, req, http.StatusOK)

		fingerprintPublicKeys := DecodeJSON(t, resp, []api.PublicKey{})
		assert.Equal(t, newPublicKey.Fingerprint, fingerprintPublicKeys[0].Fingerprint)
		assert.Equal(t, newPublicKey.ID, fingerprintPublicKeys[0].ID)
		assert.Equal(t, user.ID, fingerprintPublicKeys[0].Owner.ID)
	}

	// Fail search by fingerprint
	req = NewRequest(t, "GET", fmt.Sprintf("/api/v1/user/keys?fingerprint=%sA", newPublicKey.Fingerprint)).
		AddTokenAuth(token)
	resp = MakeRequest(t, req, http.StatusOK)

	fingerprintPublicKeys := DecodeJSON(t, resp, []api.PublicKey{})
	assert.Empty(t, fingerprintPublicKeys)

	// Fail searching for wrong users key
	req = NewRequest(t, "GET", fmt.Sprintf("/api/v1/users/%s/keys?fingerprint=%s", "user2", newPublicKey.Fingerprint)).
		AddTokenAuth(token)
	resp = MakeRequest(t, req, http.StatusOK)

	fingerprintPublicKeys = DecodeJSON(t, resp, []api.PublicKey{})
	assert.Empty(t, fingerprintPublicKeys)

	// Now login as user 2
	session2 := loginUser(t, "user2")
	token2 := getTokenForLoggedInUser(t, session2, auth_model.AccessTokenScopeWriteUser)

	// Should find key even though not ours, but we shouldn't know whose it is
	for _, url := range []string{
		"/api/v1/user/keys?fingerprint=" + newPublicKey.Fingerprint,
		fmt.Sprintf("/api/v1/users/%s/keys?fingerprint=%s", user.Name, newPublicKey.Fingerprint),
	} {
		req = NewRequest(t, "GET", url).AddTokenAuth(token2)
		resp = MakeRequest(t, req, http.StatusOK)

		fingerprintPublicKeys := DecodeJSON(t, resp, []api.PublicKey{})
		assert.Equal(t, newPublicKey.Fingerprint, fingerprintPublicKeys[0].Fingerprint)
		assert.Equal(t, newPublicKey.ID, fingerprintPublicKeys[0].ID)
		assert.Nil(t, fingerprintPublicKeys[0].Owner)
	}

	// Fail when searching for key if it is not ours
	req = NewRequest(t, "GET", fmt.Sprintf("/api/v1/users/%s/keys?fingerprint=%s", "user2", newPublicKey.Fingerprint)).
		AddTokenAuth(token2)
	resp = MakeRequest(t, req, http.StatusOK)

	fingerprintPublicKeys = DecodeJSON(t, resp, []api.PublicKey{})
	assert.Empty(t, fingerprintPublicKeys)
}
