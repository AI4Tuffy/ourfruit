// Copyright 2024 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package modelmigration

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/test"

	"github.com/stretchr/testify/assert"
)

func TestMigrations(t *testing.T) {
	defer test.MockVariableValue(&preparedMigrations)()
	preparedMigrations = []*migration{
		{idNumber: 373},
		{idNumber: 374},
	}
	assert.EqualValues(t, 375, calcDBVersion(preparedMigrations))
	assert.EqualValues(t, 375, ExpectedDBVersion())

	assert.EqualValues(t, 374, migrationIDNumberToDBVersion(373))

	assert.Equal(t, []*migration{{idNumber: 373}, {idNumber: 374}}, getPendingMigrations(373, preparedMigrations))
	assert.Equal(t, []*migration{{idNumber: 374}}, getPendingMigrations(374, preparedMigrations))
	assert.Equal(t, []*migration{}, getPendingMigrations(375, preparedMigrations))
}
