// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/AI4Tuffy/ourfruit/modules/json"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func runPaperCLI(t *testing.T, serverURL, token string, args ...string) (string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	app := NewCommand()
	app.Writer = &stdout
	app.ErrWriter = &stderr
	fullArgs := append([]string{"paper", "--url", serverURL, "--token", token}, args...)
	err := app.Run(t.Context(), fullArgs)
	if err == nil {
		return stdout.String(), ExitOK
	}
	if exitErr, ok := errors.AsType[cli.ExitCoder](err); ok {
		return stdout.String(), exitErr.ExitCode()
	}
	return stdout.String(), ExitError
}

func TestPaperCLISubcommands(t *testing.T) {
	var buildCalls atomic.Int32
	var mergedBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/search":
			switch r.URL.Query().Get("view") {
			case "latest":
				_ = json.NewEncoder(w).Encode(api.SearchResults{OK: true})
			case "battle_tested":
				w.WriteHeader(http.StatusGone)
				_ = json.NewEncoder(w).Encode(api.RetiredPaperView{Code: "paper_view_retired", Message: "View retired"})
			default:
				t.Errorf("unexpected view %q", r.URL.Query().Get("view"))
			}
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/user/repos":
			assert.Equal(t, "token secret", r.Header.Get("Authorization"))
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(api.Repository{FullName: "lab/atlas", DefaultBranch: "main"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/lab/atlas/paper/revisions":
			_ = json.NewEncoder(w).Encode([]api.PaperRevision{{ID: 9, Version: "v1", Commit: "abc123", Title: "First"}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/lab/atlas/paper":
			assert.Equal(t, "9", r.URL.Query().Get("revision"))
			_ = json.NewEncoder(w).Encode(api.PaperSnapshot{Title: "Atlas", Version: "v1", Commit: "abc123"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/lab/atlas/paper/citation":
			_ = json.NewEncoder(w).Encode(api.PaperCitation{FileName: "CITATION.bib", BibTeX: "@article{atlas}"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/lab/atlas/paper/pdf":
			_, _ = w.Write([]byte("%PDF-1.4\ntest\n"))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/lab/atlas/paper/builds":
			n := buildCalls.Add(1)
			state := "pending"
			if n >= 2 {
				state = "success"
			}
			_ = json.NewEncoder(w).Encode(api.PaperBuildStatus{Commit: "def456", OverallState: state, PDFReady: n >= 2})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/lab/atlas/pulls/2/merge":
			_ = json.NewDecoder(r.Body).Decode(&mergedBody)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/lab/atlas/paper/revisions":
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "insufficient permissions"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	_, code := runPaperCLI(t, srv.URL, "secret", "--json", "feed")
	assert.Equal(t, ExitOK, code)
	out, code := runPaperCLI(t, srv.URL, "secret", "--json", "feed", "--view", "battle_tested")
	assert.Equal(t, ExitUsage, code)
	assert.Contains(t, out, `"paper_view_retired"`)

	out, code = runPaperCLI(t, srv.URL, "secret", "--json", "create", "atlas", "--title", "Atlas Study")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, `"lab/atlas"`)

	out, code = runPaperCLI(t, srv.URL, "secret", "--json", "get", "lab/atlas", "--version", "v1")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, `"abc123"`)

	out, code = runPaperCLI(t, srv.URL, "secret", "cite", "lab/atlas", "--format", "bibtex")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, "@article{atlas}")

	pdfDest := filepath.Join(t.TempDir(), "downloaded.pdf")
	out, code = runPaperCLI(t, srv.URL, "secret", "--json", "pdf", "lab/atlas", "--output", pdfDest)
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, pdfDest)
	rawPDF, err := os.ReadFile(pdfDest)
	require.NoError(t, err)
	assert.Equal(t, "%PDF-1.4\ntest\n", string(rawPDF))

	out, code = runPaperCLI(t, srv.URL, "secret", "--json", "build", "status", "lab/atlas", "--wait", "--interval", "15ms")
	assert.Equal(t, ExitOK, code)
	assert.Contains(t, out, `"success"`)
	assert.GreaterOrEqual(t, buildCalls.Load(), int32(2))

	_, code = runPaperCLI(t, srv.URL, "secret", "--json", "pr", "merge", "lab/atlas", "2", "--expect-head", "def456")
	assert.Equal(t, ExitOK, code)
	assert.Equal(t, "def456", mergedBody["head_commit_id"])

	out, code = runPaperCLI(t, srv.URL, "secret", "--json", "publish", "lab/atlas", "--commit", "def456", "--title", "Try")
	assert.Equal(t, ExitAuth, code)
	assert.Contains(t, out, `"forbidden"`)
}
