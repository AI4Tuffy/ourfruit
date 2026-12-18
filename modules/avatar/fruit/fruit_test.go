// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package fruit

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMake(t *testing.T) {
	assert.NotEqual(t, Make(48, []byte("a")), Make(48, []byte("b")))
	for i := range 100 { // enough seeds to draw every shape
		img := Make(16, []byte(strconv.Itoa(i)))
		assert.Equal(t, 16, img.Bounds().Dx())
		assert.NotEqual(t, img.At(0, 0), img.At(8, 10), "seed %d draws no fruit", i)
	}
}
