// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	papercli "github.com/AI4Tuffy/ourfruit/cmd/paper/cli"
	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/queue"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	paper_web "github.com/AI4Tuffy/ourfruit/routers/web/paper"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaperReaderAndDiscussions(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-reader")
		create := NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{"name": ctx.Reponame, "paper_title": "New study", "private": true}).AddTokenAuth(ctx.Token)
		createdRepo := DecodeJSON(t, ctx.Session.MakeRequest(t, create, http.StatusCreated), &api.Repository{})
		root := "/user2/paper-reader"
		call := func(method, path string, body any, status int) *api.FileResponse {
			req := NewRequestWithJSON(t, method, "/api/v1/repos"+root+path, body).AddTokenAuth(ctx.Token)
			return DecodeJSON(t, ctx.Session.MakeRequest(t, req, status), &api.FileResponse{})
		}
		encode := func(body string) string {
			return base64.StdEncoding.EncodeToString([]byte("---\ntitle: Sample study\nauthors: [Ada, Lee]\n---\n## Results\n" + body))
		}
		apiRoot := "/api/v1/repos" + root
		request := func(path string) *RequestWrapper { return NewRequest(t, "GET", apiRoot+path).AddTokenAuth(ctx.Token) }
		snapshot := func(query string) *api.PaperSnapshot {
			return DecodeJSON(t, ctx.Session.MakeRequest(t, request("/paper"+query), http.StatusOK), &api.PaperSnapshot{})
		}
		initial := snapshot("")
		assert.Equal(t, "New study", initial.Title)
		assert.True(t, initial.Draft)
		ctx.Session.MakeRequest(t, request("/contents/README.md"), http.StatusNotFound)
		current := DecodeJSON(t, ctx.Session.MakeRequest(t, request("/contents/paper.md"), http.StatusOK), &api.ContentsResponse{})
		file := call("PUT", "/contents/paper.md", &api.UpdateFileOptions{SHA: current.SHA, ContentBase64: encode("First finding")}, http.StatusOK)
		get := func(path string) string {
			return ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+path), http.StatusOK).Body.String()
		}
		assert.Contains(t, get(""), "Working draft")
		materialsPath := "/materials?paper_commit=" + file.Commit.SHA
		materials := get(materialsPath)
		assert.Contains(t, materials, "No supplementary materials accompany this revision.")
		assert.NotContains(t, materials, materialsPath+"/paper.md")
		assert.NotContains(t, materials, "/materials/zip/")
		ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/materials/zip/"+file.Commit.SHA), http.StatusNotFound)
		assert.NotContains(t, materials, "Repository tools")
		old := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/src/commit/"+file.Commit.SHA), http.StatusSeeOther)
		assert.Equal(t, root+materialsPath, old.Header().Get("Location"))
		for _, name := range []string{"materials/data/README.en.md", "materials/paper.pdf", "materials/.notes/draft.csv"} {
			call("POST", "/contents/"+name, &api.CreateFileOptions{ContentBase64: encode("Internal")}, http.StatusCreated)
		}
		csv := "records,duplicates,unique\n1200,52,1148\n"
		data := call("POST", "/contents/materials/data/counts.csv", &api.CreateFileOptions{ContentBase64: base64.StdEncoding.EncodeToString([]byte(csv))}, http.StatusCreated)
		updated := get("/materials?paper_commit=" + data.Commit.SHA)
		assert.Contains(t, updated, "/materials/file/"+data.Commit.SHA+"/data/counts.csv")
		assert.NotContains(t, updated, "README")
		assert.NotContains(t, updated, "paper.pdf")
		assert.NotContains(t, updated, ".notes")
		download := root + "/materials/zip/" + data.Commit.SHA
		assert.Contains(t, updated, download)
		assert.Equal(t, csv, get("/materials/file/"+data.Commit.SHA+"/data/counts.csv"))
		for _, excluded := range []string{"data/README.en.md", "paper.pdf", ".notes/draft.csv"} {
			ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/materials/file/"+data.Commit.SHA+"/"+excluded), http.StatusNotFound)
		}
		pinned := snapshot("?paper_commit=" + data.Commit.SHA)
		require.Len(t, pinned.Materials, 1)
		assert.Equal(t, "data/counts.csv", pinned.Materials[0].Path)
		assert.Contains(t, get("?paper_commit="+data.Commit.SHA), `href="`+root+`?draft=true"`, "unpublished snapshots link back to the draft")
		materialURL, err := url.Parse(pinned.Materials[0].DownloadURL)
		require.NoError(t, err)
		downloaded := ctx.Session.MakeRequest(t, NewRequest(t, "GET", materialURL.RequestURI()).AddTokenAuth(ctx.Token), http.StatusOK)
		assert.Equal(t, csv, downloaded.Body.String())
		MakeRequest(t, NewRequest(t, "GET", download), http.StatusNotFound)
		archive := ctx.Session.MakeRequest(t, NewRequest(t, "GET", download), http.StatusOK).Body.Bytes()
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		require.NoError(t, err)
		require.Len(t, zr.File, 1)
		assert.Equal(t, "data/counts.csv", zr.File[0].Name)
		rc, err := zr.File[0].Open()
		require.NoError(t, err)
		got, err := io.ReadAll(rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		assert.Equal(t, csv, string(got))
		t.Run("MaterialsArchiveLimit", func(t *testing.T) {
			defer test.MockVariableValue(&paper_web.MaxMaterialArchiveBytes, int64(len(csv)-1))()
			ctx.Session.MakeRequest(t, NewRequest(t, "GET", download), http.StatusRequestEntityTooLarge)
		})
		assert.NotContains(t, get(materialsPath), "data/counts.csv")
		bib := base64.StdEncoding.EncodeToString([]byte("@article{study, title={Sample study}, author={Ada and Lee}}"))
		call("POST", "/contents/CITATION.bib", &api.CreateFileOptions{ContentBase64: bib}, http.StatusCreated)
		editionCommit := snapshot("?draft=true").Commit
		edition := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{Commit: editionCommit, Title: "Initial study"}).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperRevision{})
		call("PUT", "/contents/paper.md", &api.UpdateFileOptions{SHA: file.Content.SHA, ContentBase64: encode("Corrected finding")}, http.StatusOK)
		assert.Equal(t, edition.ID, snapshot("").RevisionID)
		assert.Contains(t, get(""), "First finding")
		assert.Contains(t, get(""), `<li><a href="#results">Results</a></li>`, "contents are rendered with the page")
		assert.Contains(t, get(""), "Cite this paper")
		assert.Contains(t, get("?draft=true"), "Corrected finding")
		revisionBody := api.PublishPaperRevisionOption{Commit: initial.Commit, Title: "Fix sample count"}
		revisionRequest := func(token string) *RequestWrapper {
			return NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", revisionBody).AddTokenAuth(token)
		}
		MakeRequest(t, revisionRequest(ctx.Token), http.StatusConflict)
		revisionBody.Commit = snapshot("?draft=true").Commit
		readOnly := getUserToken(t, "user2", auth_model.AccessTokenScopeReadRepository)
		MakeRequest(t, revisionRequest(readOnly), http.StatusForbidden)
		published := DecodeJSON(t, MakeRequest(t, revisionRequest(ctx.Token), http.StatusOK), &api.PaperRevision{})
		assert.Equal(t, revisionBody.Commit, published.Commit)
		assert.Equal(t, revisionBody.Title, published.Title)
		assert.Equal(t, "v2", published.Version)
		assert.Equal(t, published.ID, snapshot("").RevisionID)
		assert.Equal(t, "v2", snapshot("").Version)
		assert.Equal(t, "v1", snapshot(fmt.Sprintf("?revision=%d", edition.ID)).Version)

		// Republishing an already-published commit returns the original revision idempotently.
		republishEdition := NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{Commit: editionCommit, Title: "Duplicate"}).AddTokenAuth(ctx.Token)
		sameEdition := DecodeJSON(t, MakeRequest(t, republishEdition, http.StatusOK), &api.PaperRevision{})
		assert.Equal(t, edition.ID, sameEdition.ID)
		assert.Equal(t, "v1", sameEdition.Version)

		// Published paper revision tags cannot be deleted.
		ctx.Session.MakeRequest(t, NewRequest(t, "POST", fmt.Sprintf("%s/tags/delete?tag=%s", root, url.QueryEscape(paper_model.RevisionTagPrefix+published.Commit))), http.StatusOK)
		assert.Equal(t, published.Commit, snapshot(fmt.Sprintf("?revision=%d", published.ID)).Commit)

		retry := ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", root+"/revisions", map[string]string{"title": "Retry", "commit": published.Commit}), http.StatusOK)
		assert.Equal(t, fmt.Sprintf("%s?revision=%d", root, published.ID), test.RedirectURL(retry))
		assert.Equal(t, 1, strings.Count(get("/revisions"), "Fix sample count"))
		homeHTML := get("")
		assert.Contains(t, homeHTML, "Corrected finding")
		assert.Contains(t, homeHTML, "repo-header-watch")
		assert.Contains(t, homeHTML, root+"/src/branch/"+createdRepo.DefaultBranch)
		assert.Contains(t, homeHTML, "js-clone-url")
		assert.Contains(t, homeHTML, "v2")
		assert.Contains(t, homeHTML, fmt.Sprintf(`%s?revision=%d"`, root, edition.ID), "version selector lists older revisions")
		assert.Contains(t, get(fmt.Sprintf("?revision=%d", edition.ID)), "First finding")
		assert.Contains(t, get(fmt.Sprintf("?revision=%d", edition.ID)), "Ada · Lee")
		revisionsHTML := get("/revisions")
		assert.Contains(t, revisionsHTML, "Initial study")
		assert.Contains(t, revisionsHTML, "v1")
		assert.Contains(t, revisionsHTML, "v2")
		ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"?revision=999999"), http.StatusNotFound)
		ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/discussions"), http.StatusOK)
		MakeRequest(t, NewRequest(t, "GET", root), http.StatusNotFound)
		MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper"), http.StatusNotFound)
		for _, query := range []string{"?revision=-1", "?draft=true&revision=1"} {
			MakeRequest(t, request("/paper"+query), http.StatusBadRequest)
		}

		assert.Contains(t, get("/discussions?commit="+file.Commit.SHA+"&section=sec+2"), "?paper_commit="+file.Commit.SHA+"#sec%202")
		topic := NewRequestWithValues(t, "POST", root+"/discussions", map[string]string{
			"title": "How were samples counted?", "content": "Were repeats included?", "commit": file.Commit.SHA, "section": "user-content-results",
		})
		ctx.Session.MakeRequest(t, topic, http.StatusOK)
		assert.Contains(t, get("/discussions"), "How were samples counted?")
		thread := get("/discussions/1")
		issuesHTML := get("/issues/1")
		assert.Contains(t, issuesHTML, "Were repeats included?")
		assert.Contains(t, issuesHTML, `href="`+root+`/issues/new"`)
		assert.Contains(t, thread, "Were repeats included?")
		assert.Contains(t, thread, `href="`+root+`/discussions">`)
		assert.NotContains(t, thread, `href="`+root+`/issues/new"`)
		assert.Contains(t, thread, "?paper_commit="+file.Commit.SHA+"#user-content-results")
		assert.Contains(t, get("?paper_commit="+file.Commit.SHA), "First finding")
		req := NewRequestWithJSON(t, "POST", "/api/v1/repos"+root+"/issues", api.CreateIssueOption{Title: "Engineering issue"}).AddTokenAuth(ctx.Token)
		ctx.Session.MakeRequest(t, req, http.StatusCreated)
		assert.Contains(t, get("/discussions"), "Engineering issue")
		agentTopic := api.CreateDiscussionOption{Title: "Replication result", Body: "I reproduced the table.", Commit: published.Commit, Section: "user-content-results"}
		createTopic := NewRequestWithJSON(t, "POST", apiRoot+"/discussions", agentTopic).AddTokenAuth(ctx.Token)
		created := DecodeJSON(t, MakeRequest(t, createTopic, http.StatusCreated), &api.Issue{})
		require.NotNil(t, created.Anchor)
		assert.Equal(t, agentTopic.Body, created.Body)
		assert.Equal(t, published.Commit, created.Anchor.Commit)
		assert.Contains(t, get(fmt.Sprintf("/discussions/%d", created.Index)), "?paper_commit="+published.Commit+"#user-content-results")
		topics := DecodeJSON(t, MakeRequest(t, request("/discussions"), http.StatusOK), &[]api.Issue{})
		require.Len(t, *topics, 3)
		assert.Equal(t, "Replication result", (*topics)[0].Title)
		assert.Contains(t, get(""), `data-discussion-count="1"`)
		agentTopic.Section = "unknown-section"
		MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/discussions", agentTopic).AddTokenAuth(ctx.Token), http.StatusBadRequest)
		agentTopic.Section = "results"
		agentTopic.TopicType = "challenge"
		challenge := DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/discussions", agentTopic).AddTokenAuth(ctx.Token), http.StatusCreated), &api.Issue{})
		threadURL := fmt.Sprintf("%s/discussions/%d", root, challenge.Index)
		post := func(path string, form map[string]string, status int) string {
			return test.RedirectURL(ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", threadURL+path, form), status))
		}
		post("/resolve", map[string]string{"version": "2"}, http.StatusBadRequest)
		post("/suggest", map[string]string{"original_text": "Corrected finding", "suggested_text": "Rechecked finding"}, http.StatusOK)
		var edit paper_model.SuggestedEdit
		found, err := db.GetEngine(t.Context()).Where("issue_id = ?", challenge.ID).Get(&edit)
		require.NoError(t, err)
		require.True(t, found)
		apply := fmt.Sprintf("/suggestions/%d/apply", edit.ID)
		applied := post(apply, nil, http.StatusOK)
		assert.Contains(t, applied, "/commit/")
		assert.Equal(t, applied, post(apply, nil, http.StatusOK))
		assert.Contains(t, get("?draft=true"), "Rechecked finding")
		assert.Contains(t, get(""), "Corrected finding")
		revisionBody = api.PublishPaperRevisionOption{Commit: snapshot("?draft=true").Commit, Title: "Respond to review", RequestID: "review-1"}
		third := DecodeJSON(t, MakeRequest(t, revisionRequest(ctx.Token), http.StatusOK), &api.PaperRevision{})
		again := DecodeJSON(t, MakeRequest(t, revisionRequest(ctx.Token), http.StatusOK), &api.PaperRevision{})
		require.Equal(t, third.ID, again.ID)
		revisionBody.Title = "Different request"
		MakeRequest(t, revisionRequest(ctx.Token), http.StatusConflict)
		post("/suggest", map[string]string{"original_text": "Corrected finding", "suggested_text": "Conflicting edit"}, http.StatusOK)
		var stale paper_model.SuggestedEdit
		has, err := db.GetEngine(t.Context()).Where("issue_id = ? AND id > ?", challenge.ID, edit.ID).Get(&stale)
		require.NoError(t, err)
		require.True(t, has)
		post(fmt.Sprintf("/suggestions/%d/apply", stale.ID), nil, http.StatusConflict)
		assert.Contains(t, get("?draft=true"), "Rechecked finding")

		post("/resolve", map[string]string{"version": "3"}, http.StatusOK)
		assert.Contains(t, get(fmt.Sprintf("/discussions/%d", challenge.Index)), fmt.Sprintf("?revision=%d", third.ID))
		renamed := "paper-reader-renamed"
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "PATCH", apiRoot, api.EditRepoOption{Name: &renamed}).AddTokenAuth(ctx.Token), http.StatusOK)
		updatedThread := ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/"+renamed+"/discussions/1"), http.StatusOK).Body.String()
		assert.Contains(t, updatedThread, "/user2/"+renamed+"?paper_commit="+file.Commit.SHA+"#user-content-results")
		resolved, oldRev, err := paper.ResolveReference(t.Context(), paper.Reference{Paper: "user2/paper-reader", Version: "v1"})
		require.NoError(t, err)
		assert.Equal(t, createdRepo.ID, resolved.ID)
		assert.Equal(t, edition.ID, oldRev.ID)
		prReq := NewRequest(t, "GET", "/api/v1/repos/user2/repo1/discussions").AddTokenAuth(ctx.Token)
		existing := DecodeJSON(t, MakeRequest(t, prReq, http.StatusOK), &[]api.Issue{})
		require.NotEmpty(t, *existing)
		for _, topic := range *existing {
			assert.Nil(t, topic.PullRequest)
		}
	})
}

func TestPaperPullPreviewAndStatus(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-pr-preview")
		create := NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{
			"name": ctx.Reponame, "paper_title": "Base Study", "private": true,
		}).AddTokenAuth(ctx.Token)
		createdRepo := DecodeJSON(t, ctx.Session.MakeRequest(t, create, http.StatusCreated), &api.Repository{})

		root := "/user2/paper-pr-preview"
		apiRoot := "/api/v1/repos" + root
		callFile := func(method, path string, body any, status int) *api.FileResponse {
			req := NewRequestWithJSON(t, method, apiRoot+path, body).AddTokenAuth(ctx.Token)
			return DecodeJSON(t, ctx.Session.MakeRequest(t, req, status), &api.FileResponse{})
		}
		encode := func(body string) string {
			return base64.StdEncoding.EncodeToString([]byte("---\ntitle: Base Study\nauthors: [Ada]\nabstract: Figure measurements.\n---\n" + body))
		}

		// Seed image and publish baseline edition on default branch.
		callFile("POST", "/contents/figures/chart.png", &api.CreateFileOptions{
			ContentBase64: base64.StdEncoding.EncodeToString([]byte("png-data")),
		}, http.StatusCreated)
		current := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		baseFile := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			SHA:           current.SHA,
			ContentBase64: encode("Baseline section"),
		}, http.StatusOK)

		relReq := NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{
			Commit: baseFile.Commit.SHA,
			Title:  "Baseline v1",
		}).AddTokenAuth(ctx.Token)
		DecodeJSON(t, ctx.Session.MakeRequest(t, relReq, http.StatusOK), &api.PaperRevision{})

		// Create PR branch and commit valid manuscript revision.
		branchReq := NewRequestWithJSON(t, "POST", apiRoot+"/branches", api.CreateBranchRepoOption{
			BranchName:    "rev-fig",
			OldBranchName: createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token)
		ctx.Session.MakeRequest(t, branchReq, http.StatusCreated)

		headFile := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			FileOptions:   api.FileOptions{BranchName: "rev-fig"},
			SHA:           baseFile.Content.SHA,
			ContentBase64: encode("Proposed revision\n\n![Chart](figures/chart.png)"),
		}, http.StatusOK)

		prReq := NewRequestWithJSON(t, "POST", apiRoot+"/pulls", api.CreatePullRequestOption{
			Title: "Update manuscript figure",
			Head:  "rev-fig",
			Base:  createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token)
		pr := DecodeJSON(t, ctx.Session.MakeRequest(t, prReq, http.StatusCreated), &api.PullRequest{})

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		// Verify web preview and compare mode.
		previewHTML := ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/pulls/%d/preview?view=compare", root, pr.Index)), http.StatusOK).Body.String()
		assert.Contains(t, previewHTML, "Manuscript preview passed all static checks.")
		assert.Contains(t, previewHTML, "Proposed revision")
		assert.Contains(t, previewHTML, "Baseline section")

		// Verify API preview & media URL permissions for private PR.
		apiPreview := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/pulls/%d/paper-preview", apiRoot, pr.Index)).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperPullPreview{})
		assert.True(t, apiPreview.Valid)
		assert.Empty(t, apiPreview.Issues)
		assert.Equal(t, headFile.Commit.SHA, apiPreview.HeadCommit)
		assert.Contains(t, apiPreview.RenderedHTML, "Proposed revision")
		assert.Contains(t, apiPreview.RenderedHTML, root+"/media/commit/"+headFile.Commit.SHA+"/figures/chart.png")

		mediaURL := root + "/media/commit/" + headFile.Commit.SHA + "/figures/chart.png"
		assert.Equal(t, "png-data", ctx.Session.MakeRequest(t, NewRequest(t, "GET", mediaURL), http.StatusOK).Body.String())
		MakeRequest(t, NewRequest(t, "GET", mediaURL), http.StatusNotFound)
		MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/pulls/%d/preview", root, pr.Index)), http.StatusNotFound)
		MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/pulls/%d/paper-preview", apiRoot, pr.Index)), http.StatusNotFound)

		// Verify paper/manuscript commit status is success on the PR head commit.
		statuses := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/commits/%s/statuses", apiRoot, headFile.Commit.SHA)).AddTokenAuth(ctx.Token), http.StatusOK), &[]api.CommitStatus{})
		require.NotEmpty(t, *statuses)
		assert.Equal(t, "paper/manuscript", (*statuses)[0].Context)
		assert.Equal(t, "success", string((*statuses)[0].State))

		// Push a broken image reference to PR branch; confirm failure check & published edition stays intact.
		brokenFile := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			FileOptions:   api.FileOptions{BranchName: "rev-fig"},
			SHA:           headFile.Content.SHA,
			ContentBase64: encode("Broken revision\n\n![Missing](figures/missing-chart.png)"),
		}, http.StatusOK)

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		brokenPreview := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/pulls/%d/paper-preview", apiRoot, pr.Index)).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperPullPreview{})
		assert.False(t, brokenPreview.Valid)
		require.NotEmpty(t, brokenPreview.Issues)
		assert.Equal(t, "missing_image", brokenPreview.Issues[0].Code)
		assert.Equal(t, "figures/missing-chart.png", brokenPreview.Issues[0].Target)

		brokenHTML := ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/pulls/%d/preview", root, pr.Index)), http.StatusOK).Body.String()
		assert.Contains(t, brokenHTML, "figures/missing-chart.png")

		require.Eventually(t, func() bool {
			resp := ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/commits/%s/statuses", apiRoot, brokenFile.Commit.SHA)).AddTokenAuth(ctx.Token), http.StatusOK)
			list := DecodeJSON(t, resp, &[]api.CommitStatus{})
			return len(*list) > 0 && (*list)[0].Context == "paper/manuscript" && string((*list)[0].State) == "failure"
		}, 5*time.Second, 50*time.Millisecond)

		// Published edition on home page remains untouched.
		homeHTML := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root), http.StatusOK).Body.String()
		assert.Contains(t, homeHTML, "Baseline section")
		assert.NotContains(t, homeHTML, "Broken revision")
	})
}

func TestPaperAutoPublishOnMerge(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-auto-publish")
		create := NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{
			"name": ctx.Reponame, "paper_title": "Auto Study", "private": true,
		}).AddTokenAuth(ctx.Token)
		createdRepo := DecodeJSON(t, ctx.Session.MakeRequest(t, create, http.StatusCreated), &api.Repository{})

		root := "/user2/paper-auto-publish"
		apiRoot := "/api/v1/repos" + root
		callFile := func(method, path string, body any, status int) *api.FileResponse {
			req := NewRequestWithJSON(t, method, apiRoot+path, body).AddTokenAuth(ctx.Token)
			return DecodeJSON(t, ctx.Session.MakeRequest(t, req, status), &api.FileResponse{})
		}
		encode := func(body string) string {
			return base64.StdEncoding.EncodeToString([]byte("---\ntitle: Auto Study\nauthors: [Ada]\n---\n" + body))
		}

		// Verify settings toggle is off initially and can be enabled via repository settings.
		settingsPage := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/settings"), http.StatusOK).Body.String()
		assert.Contains(t, settingsPage, `name="releases_auto_publish_on_merge"`)
		assert.NotContains(t, settingsPage, "Enabled by user2.")

		saveSettings := NewRequestWithValues(t, "POST", root+"/settings", map[string]string{
			"action":                         "advanced",
			"enable_code":                    "on",
			"enable_internal_tracker":        "on",
			"issues_creation_restriction":    "reader",
			"releases_auto_publish_on_merge": "on",
			"enable_pulls":                   "on",
			"pulls_creation_restriction":     "reader",
			"pulls_allow_merge":              "on",
			"pulls_allow_merge_update":       "on",
			"pulls_default_merge_style":      "merge",
			"pulls_default_update_style":     "merge",
		})
		ctx.Session.MakeRequest(t, saveSettings, http.StatusOK)

		updatedSettings := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/settings"), http.StatusOK).Body.String()
		assert.Contains(t, updatedSettings, "Enabled by user2.")

		// Publish baseline v1.
		callFile("POST", "/contents/figures/chart.png", &api.CreateFileOptions{
			ContentBase64: base64.StdEncoding.EncodeToString([]byte("png-data")),
		}, http.StatusCreated)
		current := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		baseFile := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			SHA:           current.SHA,
			ContentBase64: encode("Baseline v1 section"),
		}, http.StatusOK)
		v1 := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{
			Commit: baseFile.Commit.SHA,
			Title:  "Baseline v1",
		}).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperRevision{})
		assert.Equal(t, "v1", v1.Version)

		// PR #1: valid manuscript change -> stale head_commit_id returns 409, valid head merges and auto-publishes v2.
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/branches", api.CreateBranchRepoOption{
			BranchName:    "rev-auto",
			OldBranchName: createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated)
		headFile := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			FileOptions:   api.FileOptions{BranchName: "rev-auto"},
			SHA:           baseFile.Content.SHA,
			ContentBase64: encode("Auto-published finding\n\n![Chart](figures/chart.png)"),
		}, http.StatusOK)
		pr1 := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/pulls", api.CreatePullRequestOption{
			Title: "Clarify figures",
			Head:  "rev-auto",
			Base:  createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.PullRequest{})

		staleMerge := NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", apiRoot, pr1.Index), map[string]any{
			"Do":             "merge",
			"head_commit_id": strings.Repeat("0", len(headFile.Commit.SHA)),
		}).AddTokenAuth(ctx.Token)
		ctx.Session.MakeRequest(t, staleMerge, http.StatusConflict)

		validMerge := NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", apiRoot, pr1.Index), map[string]any{
			"Do":             "merge",
			"head_commit_id": headFile.Commit.SHA,
		}).AddTokenAuth(ctx.Token)
		ctx.Session.MakeRequest(t, validMerge, http.StatusOK)

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		var published *api.PaperSnapshot
		require.Eventually(t, func() bool {
			published = DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperSnapshot{})
			return !published.Draft && published.Version == "v2"
		}, 5*time.Second, 50*time.Millisecond)

		homeHTML := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root), http.StatusOK).Body.String()
		assert.Contains(t, homeHTML, "Auto-published finding")
		assert.Contains(t, homeHTML, "Clarify figures")

		// PR #2: broken image fails manuscript validation -> merge does NOT auto-publish v3.
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/branches", api.CreateBranchRepoOption{
			BranchName:    "rev-broken",
			OldBranchName: createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated)
		latestPaper := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		brokenHead := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			FileOptions:   api.FileOptions{BranchName: "rev-broken"},
			SHA:           latestPaper.SHA,
			ContentBase64: encode("Unpublished broken section\n\n![Missing](figures/missing.png)"),
		}, http.StatusOK)
		pr2 := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/pulls", api.CreatePullRequestOption{
			Title: "Broken image PR",
			Head:  "rev-broken",
			Base:  createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.PullRequest{})

		mergeBroken := NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", apiRoot, pr2.Index), map[string]any{
			"Do":             "merge",
			"head_commit_id": brokenHead.Commit.SHA,
		}).AddTokenAuth(ctx.Token)
		ctx.Session.MakeRequest(t, mergeBroken, http.StatusOK)

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		afterBroken := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperSnapshot{})
		assert.Equal(t, published.RevisionID, afterBroken.RevisionID)
		assert.Equal(t, "v2", afterBroken.Version)
		assert.Contains(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"?draft=true"), http.StatusOK).Body.String(), "Unpublished broken section")
	})
}

func TestPaperExplore(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-explore")
		createPaper := func(name, title, authorsYAML, abstract string, private, publish bool) *api.Repository {
			created := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{
				"name": name, "paper_title": title, "private": private,
			}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.Repository{})
			apiRoot := "/api/v1/repos/user2/" + name
			cur := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
			content := fmt.Sprintf("---\ntitle: %s\nauthors: %s\nabstract: %s\n---\nManuscript body for %s\n", title, authorsYAML, abstract, title)
			updated := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "PUT", apiRoot+"/contents/paper.md", &api.UpdateFileOptions{
				SHA:           cur.SHA,
				ContentBase64: base64.StdEncoding.EncodeToString([]byte(content)),
			}).AddTokenAuth(ctx.Token), http.StatusOK), &api.FileResponse{})
			if name == "paper-explore-older" {
				updated = DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/contents/materials/data.csv", api.CreateFileOptions{ContentBase64: base64.StdEncoding.EncodeToString([]byte("n,mean\n10,2\n"))}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.FileResponse{})
			}
			if publish {
				DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{
					Commit: updated.Commit.SHA,
					Title:  "v1 release",
				}).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperRevision{})
			}
			return created
		}

		older := createPaper("paper-explore-older", "Older Neural Nets", "[Alice Smith]", "We benchmark shallow baselines on synthetic grids.", false, true)
		createPaper("paper-explore-newer", "Quantum Annealing Atlas", "[Bob Chen]", "Hamiltonian schedules for combinatorial search.", false, true)
		createPaper("paper-explore-draft", "Unpublished Climate Draft", "[Carol Wu]", "Draft climatology calibration notes.", false, false)
		createPaper("paper-explore-secret", "Classified Quantum Study", "[Eve Private]", "Confidential measurements.", true, true)

		// Distinguish published timestamps deterministically without sleeping, star the older paper, and add a topic.
		_, err := db.GetEngine(t.Context()).Where("repo_id = ?", older.ID).Cols("published_unix").Update(&paper_model.Revision{PublishedUnix: timeutil.TimeStampNow().Add(-120)})
		require.NoError(t, err)
		olderRepo, err := repo_model.GetRepositoryByID(t.Context(), older.ID)
		require.NoError(t, err)
		require.NoError(t, paper.SyncPaperMetadata(t.Context(), olderRepo, nil))

		ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/paper-explore-older/topics", map[string]string{
			"topics": "benchmark-grid",
		}).SetHeader("Sec-Fetch-Site", "same-origin"), http.StatusOK)
		ctx.Session.MakeRequest(t, NewRequest(t, "PUT", "/api/v1/user/starred/user2/paper-explore-older").AddTokenAuth(ctx.Token), http.StatusNoContent)

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		// Latest is public and ordered by publication date.
		anonExplore := MakeRequest(t, NewRequest(t, "GET", "/explore/repos?view=latest"), http.StatusOK).Body.String()
		assert.Contains(t, anonExplore, "Quantum Annealing Atlas")
		assert.Contains(t, anonExplore, "Older Neural Nets")
		assert.NotContains(t, anonExplore, "Unpublished Climate Draft")
		assert.NotContains(t, anonExplore, "Classified Quantum Study")
		assert.Less(t, strings.Index(anonExplore, "Quantum Annealing Atlas"), strings.Index(anonExplore, "Older Neural Nets"))

		// Sort by moststars puts starred older paper first.
		starsExplore := MakeRequest(t, NewRequest(t, "GET", "/explore/repos?sort=moststars"), http.StatusOK).Body.String()
		assert.Less(t, strings.Index(starsExplore, "Older Neural Nets"), strings.Index(starsExplore, "Quantum Annealing Atlas"))

		// Legacy draft filters cannot expose unpublished work in the public feed.
		withDrafts := MakeRequest(t, NewRequest(t, "GET", "/explore/repos?published=0"), http.StatusOK).Body.String()
		assert.NotContains(t, withDrafts, "Unpublished Climate Draft")
		assert.NotContains(t, withDrafts, "Classified Quantum Study")

		// Search by title, author, abstract, and topic.
		assert.Contains(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=Quantum"), http.StatusOK).Body.String(), "Quantum Annealing Atlas")
		assert.NotContains(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=Quantum"), http.StatusOK).Body.String(), "Classified Quantum Study")
		assert.Contains(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=Alice+Smith"), http.StatusOK).Body.String(), "Older Neural Nets")
		assert.Contains(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=combinatorial"), http.StatusOK).Body.String(), "Quantum Annealing Atlas")
		assert.Contains(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=benchmark-grid&topic=1"), http.StatusOK).Body.String(), "Older Neural Nets")

		// Even the owner sees only public papers in Explore.
		ownerExplore := ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=Quantum"), http.StatusOK).Body.String()
		assert.NotContains(t, ownerExplore, "Classified Quantum Study")

		// The dashboard lists the user's own papers, private ones included, and hides revision tag pushes from the feed.
		dashboard := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/dashboard"), http.StatusOK).Body)
		assert.Contains(t, dashboard.doc.Find(".dashboard-papers").Text(), "Classified Quantum Study")
		assert.Contains(t, dashboard.doc.Find("#activity-feed").Text(), "published revision")
		assert.NotContains(t, dashboard.doc.Find("#activity-feed").Text(), "pushed tag")

		// The home page shows the same public published papers and topics to every visitor.
		for _, home := range []string{
			MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK).Body.String(),
			ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK).Body.String(),
		} {
			assert.Contains(t, home, "Quantum Annealing Atlas")
			assert.Contains(t, home, "benchmark-grid")
			assert.NotContains(t, home, "Unpublished Climate Draft")
			assert.NotContains(t, home, "Classified Quantum Study")
		}

		rev, err := paper_model.GetLatestPaperRevision(t.Context(), older.ID)
		require.NoError(t, err)
		require.Equal(t, 2, rev.EvidenceLevel)
		repoPath := "/user2/paper-explore-older"
		apiPath := "/api/v1/repos" + repoPath + "/paper"
		verifyURL := repoPath + "/verifications?revision=" + strconv.FormatInt(rev.ID, 10)
		reader := NewAPITestContext(t, "user4", "")
		signal := api.PaperSignalOption{Revision: rev.ID, Summary: "Checked the archived dataset."}
		send := func(endpoint, token string, status int) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "POST", apiPath+endpoint, signal).AddTokenAuth(token), status)
		}
		send("/endorsements", ctx.Token, http.StatusForbidden)
		send("/endorsements", reader.Token, http.StatusCreated)
		signal.Verdict = "reproduced"
		send("/attestations", reader.Token, http.StatusBadRequest)
		signal.EvidenceURL = "https://example.org/run/1"
		send("/attestations", ctx.Token, http.StatusCreated)
		feed := func(view string) string {
			return MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/search?view="+view+"&min_evidence=L2"), http.StatusOK).Body.String()
		}
		assert.Contains(t, feed("hot_unverified"), older.Name)
		assert.NotContains(t, feed("battle_tested"), older.Name)
		send("/attestations", reader.Token, http.StatusCreated)
		assert.Contains(t, feed("battle_tested"), older.Name)
		html := reader.Session.MakeRequest(t, NewRequest(t, "GET", verifyURL), http.StatusOK).Body.String()
		assert.Contains(t, html, "example.org/run/1")
		assert.Contains(t, html, "self-report")
		discussURL := "/api/v1/repos" + repoPath + "/discussions"
		topic := DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", discussURL, api.CreateDiscussionOption{Commit: rev.CommitID, TopicType: "challenge", Title: "Check instrument repeatability"}).AddTokenAuth(reader.Token), http.StatusCreated), &api.Issue{})
		assert.NotContains(t, feed("battle_tested"), older.Name)
		assert.Contains(t, feed("challenges"), older.Name)
		signal.DiscussionID = topic.ID
		signal.EvidenceURL = ""
		signal.Verdict = "challenged"
		send("/attestations", reader.Token, http.StatusCreated)
		assert.NotContains(t, feed("battle_tested"), older.Name)
		assert.Contains(t, feed("challenges"), older.Name)
		records := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath+"/attestations"), http.StatusOK), &[]api.PaperSignal{})
		require.Len(t, *records, 2)
		assert.Contains(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", verifyURL), http.StatusOK).Body.String(), fmt.Sprintf("%s/discussions/%d", repoPath, topic.Index))
		MakeRequest(t, NewRequestWithJSON(t, "PUT", apiPath+"/bookmark", api.PaperBookmarkOption{Revision: rev.ID, Collection: "Methods"}).AddTokenAuth(reader.Token), http.StatusNoContent)
		assert.Contains(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", "/bookmarks"), http.StatusOK).Body.String(), "Methods")
		for _, test := range []struct {
			token string
			count int
		}{{reader.Token, 1}, {ctx.Token, 0}} {
			marks := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", "/api/v1/user/bookmarks").AddTokenAuth(test.token), http.StatusOK), &[]api.PaperBookmark{})
			require.Len(t, *marks, test.count)
			if test.count > 0 {
				assert.Equal(t, 1, (*marks)[0].LastReadVersion)
				assert.Equal(t, 1, (*marks)[0].LatestVersion)
			}
		}
		retract := func(token string, status int) {
			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/revisions/%d/retract", apiPath, rev.ID), api.RetractPaperOption{Reason: "Instrument calibration error"}).AddTokenAuth(token), status)
		}
		retract(reader.Token, http.StatusForbidden)
		retract(ctx.Token, http.StatusNoContent)
		assert.NotContains(t, feed("challenges"), older.Name)
		snap := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath), http.StatusOK), &api.PaperSnapshot{})
		assert.Equal(t, "retracted", snap.Status)
		assert.Contains(t, MakeRequest(t, NewRequest(t, "GET", repoPath), http.StatusOK).Body.String(), "Instrument calibration error")
		send("/attestations", reader.Token, http.StatusConflict)

		// /repo/search endpoint stays unaffected by paper_metadata and searches repo names as before.
		assert.NotContains(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/repo/search?q=Quantum"), http.StatusOK).Body.String(), "paper-explore-newer")
		assert.Contains(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/repo/search?q=paper-explore-newer"), http.StatusOK).Body.String(), "paper-explore-newer")
	})
}

func TestPaperPDFPreviewAndBuildAPI(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-pdf-preview")
		createdRepo := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{
			"name": ctx.Reponame, "paper_title": "PDF Preview Study", "private": true,
		}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.Repository{})

		root := "/user2/paper-pdf-preview"
		apiRoot := "/api/v1/repos" + root
		callFile := func(method, path string, body any, status int) *api.FileResponse {
			req := NewRequestWithJSON(t, method, apiRoot+path, body).AddTokenAuth(ctx.Token)
			return DecodeJSON(t, ctx.Session.MakeRequest(t, req, status), &api.FileResponse{})
		}

		// Update manuscript with metadata and commit a PDF on default branch, then publish v1.
		cur := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		mdBody := "---\ntitle: PDF Preview Study\nauthors: [Ada Lovelace, Alan Turing]\nabstract: Testing PDF preview and citation endpoints.\n---\n## Results\nMain text.\n"
		callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			SHA:           cur.SHA,
			ContentBase64: base64.StdEncoding.EncodeToString([]byte(mdBody)),
		}, http.StatusOK)

		gitPDF := []byte("%PDF-1.4\ncommitted-revision-pdf\n")
		pdfCommit := callFile("POST", "/contents/paper.pdf", &api.CreateFileOptions{
			ContentBase64: base64.StdEncoding.EncodeToString(gitPDF),
		}, http.StatusCreated)
		rev := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{
			Commit: pdfCommit.Commit.SHA,
			Title:  "Published with PDF",
		}).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperRevision{})

		// Verify inline PDF preview on web home + protected PDF route permissions.
		pdfViewHTML := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"?view=pdf"), http.StatusOK).Body.String()
		assert.Contains(t, pdfViewHTML, "initRepoFileView")
		assert.Contains(t, pdfViewHTML, root+"/paper/pdf/"+rev.Commit+"/paper.pdf")
		assert.Contains(t, pdfViewHTML, "View manuscript")

		pdfResp := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/paper/pdf/"+rev.Commit+"/paper.pdf"), http.StatusOK)
		assert.Equal(t, gitPDF, pdfResp.Body.Bytes())
		assert.Contains(t, pdfResp.Header().Get("Content-Type"), "application/pdf")
		assert.Contains(t, pdfResp.Header().Get("Content-Disposition"), "inline")
		MakeRequest(t, NewRequest(t, "GET", root+"/paper/pdf/"+rev.Commit+"/paper.pdf"), http.StatusNotFound)
		MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper/pdf"), http.StatusNotFound)

		// Verify /paper, /paper/revisions, /paper/citation, and /paper/pdf APIs.
		snap := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperSnapshot{})
		assert.NotEmpty(t, snap.PDFURL)
		revisions := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper/revisions").AddTokenAuth(ctx.Token), http.StatusOK), &[]api.PaperRevision{})
		require.Len(t, *revisions, 1)
		assert.Equal(t, "v1", (*revisions)[0].Version)

		cite := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper/citation").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperCitation{})
		assert.Equal(t, "paper.md", cite.FileName)
		assert.Contains(t, cite.APA, "PDF Preview Study")
		assert.Contains(t, cite.BibTeX, "Ada Lovelace and Alan Turing")

		apiPDF := ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/paper/pdf").AddTokenAuth(ctx.Token), http.StatusOK)
		assert.Equal(t, gitPDF, apiPDF.Body.Bytes())

		// Verify /paper/builds reports readiness when paper.pdf is committed in the PR branch.
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/branches", api.CreateBranchRepoOption{
			BranchName:    "pr-built-pdf",
			OldBranchName: createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated)
		curBranchMD := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md?ref=pr-built-pdf").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		headCommit := callFile("PUT", "/contents/paper.md", &api.UpdateFileOptions{
			FileOptions:   api.FileOptions{BranchName: "pr-built-pdf"},
			SHA:           curBranchMD.SHA,
			ContentBase64: base64.StdEncoding.EncodeToString([]byte(mdBody + "\nUpdated branch manuscript.\n")),
		}, http.StatusOK)

		pr := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/pulls", api.CreatePullRequestOption{
			Title: "Branch PDF check",
			Head:  "pr-built-pdf",
			Base:  createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.PullRequest{})

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		buildStatus := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", fmt.Sprintf("%s/paper/builds?pr=%d", apiRoot, pr.Index)).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperBuildStatus{})
		assert.Equal(t, headCommit.Commit.SHA, buildStatus.Commit)
		assert.Equal(t, "success", buildStatus.OverallState)
		assert.True(t, buildStatus.PDFReady)
		assert.Equal(t, paper.PDFSourceGit, buildStatus.PDFSource)
	})
}

func TestPaperCLI(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, u *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-cli-study")
		runCLI := func(token string, args ...string) (string, int) {
			t.Helper()
			var stdout, stderr bytes.Buffer
			app := papercli.NewCommand()
			app.Writer = &stdout
			app.ErrWriter = &stderr
			cmdArgs := append([]string{"paper", "--url", strings.TrimRight(u.String(), "/"), "--token", token}, args...)
			err := app.Run(t.Context(), cmdArgs)
			if err == nil {
				return stdout.String(), papercli.ExitOK
			}
			type exitCoder interface {
				ExitCode() int
			}
			if ec, ok := err.(exitCoder); ok {
				return stdout.String(), ec.ExitCode()
			}
			return stdout.String(), papercli.ExitError
		}

		createOut, code := runCLI(ctx.Token, "--json", "create", ctx.Reponame, "--title", "Agent Study", "--private")
		require.Equal(t, papercli.ExitOK, code)
		var createdRepo api.Repository
		require.NoError(t, json.Unmarshal([]byte(createOut), &createdRepo))

		apiRoot := "/api/v1/repos/user2/" + ctx.Reponame
		cur := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "PUT", apiRoot+"/contents/paper.md", &api.UpdateFileOptions{
			SHA: cur.SHA,
			ContentBase64: base64.StdEncoding.EncodeToString([]byte(
				"---\ntitle: Agent Study\nauthors: [Ada, Agent]\nabstract: End-to-end CLI flow.\n---\n## Results\nV1 findings.\n",
			)),
		}).AddTokenAuth(ctx.Token), http.StatusOK)

		pubOut, code := runCLI(ctx.Token, "--json", "publish", "user2/"+ctx.Reponame, "--title", "Publish v1", "--request-id", "cli-publish-1")
		require.Equal(t, papercli.ExitOK, code)
		var v1 api.PaperRevision
		require.NoError(t, json.Unmarshal([]byte(pubOut), &v1))
		assert.Equal(t, "v1", v1.Version)

		fullName := "user2/" + ctx.Reponame
		follow, code := runCLI(ctx.Token, "--json", "create", "user2/cli-replication", "--cite", fullName+"@v1", "--relation", "replicates", "--private")
		require.Equal(t, papercli.ExitOK, code, follow)
		assert.Contains(t, follow, "user2/cli-replication")
		report, code := runCLI(ctx.Token, "--json", "attest", fullName, "--version", "v1", "--verdict", "reproduced", "--summary", "Repeated the analysis", "--evidence", "https://example.org/run")
		require.Equal(t, papercli.ExitOK, code, report)
		var signal api.PaperSignal
		require.NoError(t, json.Unmarshal([]byte(report), &signal))
		assert.True(t, signal.SelfReported)
		_, code = runCLI(ctx.Token, "--json", "endorse", fullName, "--version", "v1", "--summary", "Self endorsement")
		assert.Equal(t, papercli.ExitAuth, code)
		feed, code := runCLI(ctx.Token, "--json", "feed", "--view", "latest")
		require.Equal(t, papercli.ExitOK, code)
		assert.NotContains(t, feed, fullName)

		getOut, code := runCLI(ctx.Token, "--json", "get", "user2/"+ctx.Reponame, "--version", "v1")
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, getOut, v1.Commit)

		revsOut, code := runCLI(ctx.Token, "--json", "revisions", "user2/"+ctx.Reponame)
		require.Equal(t, papercli.ExitOK, code)
		var revs []api.PaperRevision
		require.NoError(t, json.Unmarshal([]byte(revsOut), &revs))
		require.Len(t, revs, 1)

		citeOut, code := runCLI(ctx.Token, "--json", "cite", "user2/"+ctx.Reponame, "--version", "v1")
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, citeOut, "Agent Study")

		discOut, code := runCLI(ctx.Token, "--json", "discussion", "create", "user2/"+ctx.Reponame, "--version", "v1", "--section", "results", "--title", "Check Table 2", "--body", "Reproducing table.")
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, discOut, "Check Table 2")

		// Create PR branch and exercise pr preview, build status, pr merge --expect-head, star, and read-only auth denial.
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/branches", api.CreateBranchRepoOption{
			BranchName:    "agent-fix",
			OldBranchName: createdRepo.DefaultBranch,
		}).AddTokenAuth(ctx.Token), http.StatusCreated)
		branchCur := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md?ref=agent-fix").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
		branchUpd := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "PUT", apiRoot+"/contents/paper.md", &api.UpdateFileOptions{
			FileOptions: api.FileOptions{BranchName: "agent-fix"},
			SHA:         branchCur.SHA,
			ContentBase64: base64.StdEncoding.EncodeToString([]byte(
				"---\ntitle: Agent Study\nauthors: [Ada, Agent]\nabstract: End-to-end CLI flow.\n---\n## Results\nUpdated findings.\n",
			)),
		}).AddTokenAuth(ctx.Token), http.StatusOK), &api.FileResponse{})

		prOut, code := runCLI(ctx.Token, "--json", "pr", "create", "user2/"+ctx.Reponame, "--head", "agent-fix", "--title", "Update results", "--discussion", "1")
		require.Equal(t, papercli.ExitOK, code)
		var pr api.PullRequest
		require.NoError(t, json.Unmarshal([]byte(prOut), &pr))

		assert.Contains(t, pr.Body, "/discussions/1")
		review, code := runCLI(ctx.Token, "--json", "pr", "review", fullName, strconv.FormatInt(pr.Index, 10), "--event", "COMMENT", "--body", "Checked the updated manuscript")
		require.Equal(t, papercli.ExitOK, code, review)
		assert.Contains(t, review, "Checked the updated manuscript")

		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))

		prevOut, code := runCLI(ctx.Token, "--json", "pr", "preview", "user2/"+ctx.Reponame, strconv.FormatInt(pr.Index, 10))
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, prevOut, "Updated findings.")

		buildOut, code := runCLI(ctx.Token, "--json", "build", "status", "user2/"+ctx.Reponame, "--pr", strconv.FormatInt(pr.Index, 10))
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, buildOut, `"success"`)

		mergeOut, code := runCLI(ctx.Token, "--json", "pr", "merge", "user2/"+ctx.Reponame, strconv.FormatInt(pr.Index, 10), "--expect-head", branchUpd.Commit.SHA)
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, mergeOut, `"merged": true`)

		starOut, code := runCLI(ctx.Token, "--json", "star", "user2/"+ctx.Reponame)
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, starOut, `"starred": true`)

		readOnlyToken := getUserToken(t, "user2", auth_model.AccessTokenScopeReadRepository)
		deniedOut, code := runCLI(readOnlyToken, "--json", "publish", "user2/"+ctx.Reponame, "--title", "Unauthorized")
		assert.Equal(t, papercli.ExitAuth, code)
		assert.Contains(t, deniedOut, `"forbidden"`)
	})
}

func TestPaperCitations(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "paper-cite-origin")
		createPaper := func(name, title, references string, private bool) {
			ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{
				"name": name, "paper_title": title, "private": private,
			}).AddTokenAuth(ctx.Token), http.StatusCreated)
			apiRoot := "/api/v1/repos/user2/" + name
			cur := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot+"/contents/paper.md").AddTokenAuth(ctx.Token), http.StatusOK), &api.ContentsResponse{})
			content := fmt.Sprintf("---\ntitle: %s\n%s---\nBody\n", title, references)
			updated := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "PUT", apiRoot+"/contents/paper.md", &api.UpdateFileOptions{
				SHA: cur.SHA, ContentBase64: base64.StdEncoding.EncodeToString([]byte(content)),
			}).AddTokenAuth(ctx.Token), http.StatusOK), &api.FileResponse{})
			ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", api.PublishPaperRevisionOption{
				Commit: updated.Commit.SHA, Title: "first",
			}).AddTokenAuth(ctx.Token), http.StatusOK)
		}
		citesOrigin := "references:\n  - paper: user2/paper-cite-origin\n    version: v1\n    relation: replicates\n  - doi: 10.1000/external\n"
		createPaper("paper-cite-origin", "Origin Study", "", false)
		createPaper("paper-cite-follow", "Follow Study", citesOrigin, false)
		createPaper("paper-cite-secret", "Secret Study", citesOrigin, true)

		citedByCount := func(doc *HTMLDoc) string {
			return strings.TrimSpace(doc.Find(`a.label[href$="/paper-cite-origin/citations"]`).Text())
		}
		anon := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/citations"), http.StatusOK).Body)
		assert.Equal(t, "1", citedByCount(anon))
		assert.Contains(t, anon.doc.Find(".flex-list").Text(), "Follow Study")
		assert.NotContains(t, anon.doc.Find(".flex-list").Text(), "Secret Study")
		owner := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/citations"), http.StatusOK).Body)
		assert.Equal(t, "2", citedByCount(owner))
		mostCited := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK).Body).doc.Find(".home-ranked").Text()
		assert.Contains(t, mostCited, "Origin Study")
		assert.Contains(t, mostCited, "Cited by 1")
		refs := MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-follow/citations?tab=references"), http.StatusOK).Body.String()
		assert.Contains(t, refs, "Origin Study")

		createPage := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/repo/create?cite=user2/paper-cite-origin&version=v1&relation=replicates"), http.StatusOK).Body)
		assert.Equal(t, "user2/paper-cite-origin", createPage.doc.Find(`input[name="cite"]`).AttrOr("value", ""))
		ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", "/repo/create", map[string]string{
			"uid": "2", "repo_name": "paper-cite-built", "auto_init": "true", "default_branch": "main",
			"cite": "user2/paper-cite-origin", "cite_version": "v1", "cite_relation": "replicates",
		}), http.StatusSeeOther)
		manuscript := ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-built/raw/branch/main/paper.md"), http.StatusOK).Body.String()
		assert.Contains(t, manuscript, "paper: user2/paper-cite-origin")
		assert.Contains(t, manuscript, "relation: replicates")

		// forks are removed: neither the web fork page nor the fork API exists any more
		ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/fork"), http.StatusNotFound)
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/paper-cite-origin/forks", map[string]any{}).AddTokenAuth(ctx.Token), http.StatusNotFound)
	})
}
