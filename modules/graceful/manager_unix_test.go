// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build unix

package graceful

import (
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterServerDoesNotSignalParent(t *testing.T) {
	const parentEnv = "OURFRUIT_TEST_PARENT_PID"
	if parent := os.Getenv(parentEnv); parent != "" {
		require.Equal(t, parent, strconv.Itoa(os.Getppid()))
		manager := GetManager()
		require.True(t, manager.IsChild())
		manager.RegisterServer()
		manager.ServerDone()
		return
	}

	// The test process stands in for the supervisor that adopted the new server.
	terminated := make(chan os.Signal, 1)
	signal.Notify(terminated, syscall.SIGTERM)
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = []string{parentEnv + "=" + strconv.Itoa(os.Getpid()), listenFDsEnv + "=0"}
	output, err := cmd.CombinedOutput()
	signal.Stop(terminated)
	require.NoError(t, err, "%s", output)
	assert.Empty(t, terminated, "registering a server sent SIGTERM to its parent")
}
