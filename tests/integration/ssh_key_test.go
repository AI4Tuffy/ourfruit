// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"bytes"
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/modules/setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

// TestSSHShellWelcome covers the "shell" request, which carries no command payload unlike "exec"
func TestSSHShellWelcome(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "repo1", auth_model.AccessTokenScopeWriteUser)
		withKeyFile(t, "welcome-key", func(keyFile string) {
			t.Run("CreateUserKey", doAPICreateUserKey(ctx, "welcome-key", keyFile))

			privateKey, err := os.ReadFile(keyFile)
			require.NoError(t, err)
			signer, err := gossh.ParsePrivateKey(privateKey)
			require.NoError(t, err)

			client, err := gossh.Dial("tcp", net.JoinHostPort(setting.SSH.ListenHost, strconv.Itoa(setting.SSH.ListenPort)), &gossh.ClientConfig{
				User:            setting.SSH.BuiltinServerUser,
				Auth:            []gossh.AuthMethod{gossh.PublicKeys(signer)},
				HostKeyCallback: gossh.InsecureIgnoreHostKey(),
			})
			require.NoError(t, err)
			defer client.Close()

			session, err := client.NewSession()
			require.NoError(t, err)

			var stderr bytes.Buffer
			session.Stderr = &stderr
			require.NoError(t, session.Shell())
			require.NoError(t, session.Wait()) // fails unless the server reports exit status 0
			assert.Contains(t, stderr.String(), "You've successfully authenticated with the SSH key named welcome-key.")
		})
	})
}
