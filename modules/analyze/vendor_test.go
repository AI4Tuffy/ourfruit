// Copyright 2021 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package analyze

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsVendor(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"vendor/github.com/a/b.go", true},
		{"web/node_modules/x/index.js", true},
		{"Dependencies/lib.c", true},
		{"dist/app.js", true},
		{".vscode/settings.json", true},
		{"configure", true},
		{"a/config.guess", true},
		{"static/jquery.min.js", true},
		{"dist", false},
		{"cache", false},
		{"dependency/lib.c", false},
		{"paper/main.tex", false},
		{".gitignore", false},
		{".github/workflows/ci.yml", false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, IsVendor(tt.path), tt.path)
	}
}

func TestIsGenerated(t *testing.T) {
	assert.True(t, IsGenerated("go.sum"))
	assert.True(t, IsGenerated("web/pnpm-lock.yaml"))
	assert.True(t, IsGenerated("api/foo.pb.go"))
	assert.False(t, IsGenerated("main.go"))
	assert.False(t, IsGenerated("paper/refs.bib"))
}
