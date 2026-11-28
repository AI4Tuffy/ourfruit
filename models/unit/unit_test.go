// Copyright 2023 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package unit

import (
	"slices"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"

	"github.com/stretchr/testify/assert"
)

func mockUnitConfig(t *testing.T) {
	disabledRepoUnits := DisabledRepoUnitsGet()
	t.Cleanup(func() { DisabledRepoUnitsSet(disabledRepoUnits) })
	t.Cleanup(test.MockVariableValue(&DefaultRepoUnits, slices.Clone(DefaultRepoUnits)))
	t.Cleanup(test.MockVariableValue(&setting.Repository))
}

func TestLoadUnitConfig(t *testing.T) {
	for _, testCase := range []struct {
		name               string
		disabled, defaults []string
	}{
		{"regular", []string{"repo.issues"}, []string{"repo.code", "repo.releases", "repo.issues", "repo.pulls"}},
		{"invalid", []string{"repo.issues", "invalid.1"}, []string{"repo.code", "invalid.2", "repo.releases", "repo.issues", "repo.pulls"}},
		{"duplicate", []string{"repo.issues", "repo.issues"}, []string{"repo.code", "repo.releases", "repo.issues", "repo.pulls", "repo.code"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			mockUnitConfig(t)

			setting.Repository.DisabledRepoUnits = testCase.disabled
			setting.Repository.DefaultRepoUnits = testCase.defaults
			assert.NoError(t, LoadUnitConfig())
			assert.Equal(t, []Type{TypeIssues}, DisabledRepoUnitsGet())
			assert.Equal(t, []Type{TypeCode, TypeReleases, TypePullRequests}, DefaultRepoUnits)
		})
	}
	t.Run("empty_default", func(t *testing.T) {
		mockUnitConfig(t)

		setting.Repository.DisabledRepoUnits = []string{"repo.issues", "repo.issues"}
		setting.Repository.DefaultRepoUnits = []string{}
		assert.NoError(t, LoadUnitConfig())
		assert.Equal(t, []Type{TypeIssues}, DisabledRepoUnitsGet())
		assert.ElementsMatch(t, []Type{TypeCode, TypePullRequests, TypeReleases}, DefaultRepoUnits)
	})
}
