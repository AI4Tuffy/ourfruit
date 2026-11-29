// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCodeConfig(t *testing.T) {
	cfg := &CodeConfig{}
	assert.NoError(t, cfg.FromDB(nil))
	assert.False(t, cfg.AutoPublishOnMerge)

	cfg.AutoPublishOnMerge = true
	cfg.AutoPublishEnabledByID = 42
	cfg.AutoPublishEnabledByName = "alice"
	raw, err := cfg.ToDB()
	assert.NoError(t, err)

	decoded := &CodeConfig{}
	assert.NoError(t, decoded.FromDB(raw))
	assert.True(t, decoded.AutoPublishOnMerge)
	assert.Equal(t, int64(42), decoded.AutoPublishEnabledByID)
	assert.Equal(t, "alice", decoded.AutoPublishEnabledByName)
}
