// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package misc

import (
	"testing"

	"github.com/AI4Tuffy/ourfruit/docs/guide"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"

	"github.com/stretchr/testify/assert"
)

func TestDocsLinks(t *testing.T) {
	defer test.MockVariableValue(&setting.AppSubURL, "/sub")()
	assert.Equal(t,
		"[a](/sub/-/docs/reading#x) b [c](#y) [d](https://example.com/e.md) [f](/explore)",
		docsLinks(guide.Chinese, "[a](reading.md#x) [b](../dev/setup.md) [c](#y) [d](https://example.com/e.md) [f](/explore)"))
	assert.Equal(t, "[a](/sub/-/docs/reading) b",
		docsLinks(guide.English, "[a](reading.md) [b](../../dev/setup.md)"))
}
