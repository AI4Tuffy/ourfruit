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
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	papercli "github.com/AI4Tuffy/ourfruit/cmd/paper/cli"
	activities_model "github.com/AI4Tuffy/ourfruit/models/activities"
	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	"github.com/AI4Tuffy/ourfruit/models/db"
	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/queue"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/modules/timeutil"
	paper_web "github.com/AI4Tuffy/ourfruit/routers/web/paper"
	"github.com/AI4Tuffy/ourfruit/services/paper"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaperLaTeXSource(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, _ *url.URL) {
		ctx := NewAPITestContext(t, "user2", "latex-study")
		const source = "% notes\n\\section{Results}\nScore \\(x^2\\).\n"
		ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", "/repo/create", map[string]string{
			"uid": "2", "repo_name": ctx.Reponame, "paper_fields": "1", "private": "on",
			"paper_title": "Test paper", "paper_body_format": "latex", "paper_body": source,
		}), http.StatusSeeOther)

		const root = "/user2/latex-study"
		const apiPath = "/api/v1/repos" + root + "/paper"
		get := func(path string) *httptest.ResponseRecorder {
			return ctx.Session.MakeRequest(t, NewRequest(t, "GET", path).AddTokenAuth(ctx.Token), http.StatusOK)
		}
		snap := DecodeJSON(t, get(apiPath), &api.PaperSnapshot{})
		assert.Equal(t, "latex", snap.BodyFormat)
		download := apiPath + "/source?paper_commit=" + snap.Commit
		assert.True(t, strings.HasSuffix(snap.ManuscriptURL, download), snap.ManuscriptURL)
		res := get(download)
		assert.Contains(t, res.Header().Get("Content-Disposition"), "attachment")
		assert.Equal(t, source, res.Body.String())
		webPath := root + "/paper/source/" + snap.Commit + "/paper.tex"
		assert.Equal(t, source, ctx.Session.MakeRequest(t, NewRequest(t, "GET", webPath), http.StatusOK).Body.String())
		for _, path := range []string{download, webPath} {
			MakeRequest(t, NewRequest(t, "GET", path), http.StatusNotFound)
		}
	})
}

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
		draftHTML := get("")
		assert.Contains(t, draftHTML, "Working draft")
		assert.Contains(t, draftHTML, "paper-publish-modal")
		assert.Contains(t, get("/verifications"), "No revisions have been published yet.")
		materialsPath := "/materials?paper_commit=" + file.Commit.SHA
		materials := get(materialsPath)
		assert.Contains(t, materials, `href="`+root+`?paper_commit=`+file.Commit.SHA+`" data-shortcut-keys="g h"`)
		assert.Contains(t, materials, "No supplementary materials accompany this revision.")
		assert.NotContains(t, materials, materialsPath+"/paper.md")
		assert.Contains(t, materials, "/_upload/master/materials")
		editor := NewHTMLParser(t, strings.NewReader(get("/_new/master/materials?filename=notes.md")))
		assert.Equal(t, "materials/notes.md", editor.GetInputValueByName("tree_path"))
		assert.Contains(t, editor.Find(".menu .active.item").Text(), "Document editor")
		assert.Equal(t, "Save document", strings.TrimSpace(editor.Find("#commit-button").Text()))
		assert.Equal(t, 2, editor.Find(`a[href="`+root+`/materials?draft=true"]`).Length(), "cancelling leads back although the directory does not exist")
		editor = NewHTMLParser(t, strings.NewReader(get("/_edit/master/paper.md")))
		assert.Equal(t, "Save manuscript", strings.TrimSpace(editor.Find("#commit-button").Text()))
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
		assert.Contains(t, updated, "/src/commit/"+data.Commit.SHA+"/materials/data/counts.csv")
		preview := NewHTMLParser(t, strings.NewReader(get("/src/commit/"+data.Commit.SHA+"/materials/data/counts.csv")))
		assert.Equal(t, root+"?paper_commit="+data.Commit.SHA, preview.Find(`a[data-shortcut-keys="g h"]`).AttrOr("href", ""))
		AssertHTMLElement(t, preview, ".file-view-container", 1)
		AssertHTMLElement(t, preview, "#repo-file-commit-box, .branch-selector-dropdown", 0)
		assert.NotContains(t, preview.Find("title").Text(), data.Commit.SHA[:7])
		assert.Contains(t, updated, "<strong>1 file</strong>")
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
		draftHTML = get("?draft=true")
		assert.Contains(t, draftHTML, "Corrected finding")
		assert.NotContains(t, draftHTML, "paper-publish-modal")
		revisionBody := api.PublishPaperRevisionOption{Commit: initial.Commit, Title: "Fix sample count"}
		revisionRequest := func(token string) *RequestWrapper {
			return NewRequestWithJSON(t, "POST", apiRoot+"/paper/revisions", revisionBody).AddTokenAuth(token)
		}
		MakeRequest(t, revisionRequest(ctx.Token), http.StatusConflict)
		revisionBody.Commit = snapshot("?draft=true").Commit
		assert.Contains(t, get("/revisions"), `value="`+revisionBody.Commit+`"`)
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
		assert.NotContains(t, homeHTML, root+"/src/branch/"+createdRepo.DefaultBranch)
		assert.NotContains(t, homeHTML, "js-clone-url")
		home := NewHTMLParser(t, strings.NewReader(homeHTML))
		assert.Contains(t, home.Find(`a[href="`+root+`/revisions"]`).Text(), "Revision history")
		AssertHTMLElement(t, home, ".paper-version-selector", 0)
		assert.Contains(t, home.Find(".paper-heading").Text(), "Revised")
		assert.NotContains(t, home.Find(".paper-heading").Text(), "v2")
		passages := fmt.Sprintf("/citations/passages?revision=%d", edition.ID)
		assert.Contains(t, get(passages), "First finding")
		assert.JSONEq(t, `{"1":"modified"}`, get(passages+"&compare=2"))
		MakeRequest(t, NewRequest(t, "GET", root+passages), http.StatusNotFound)
		assert.Contains(t, get(fmt.Sprintf("?revision=%d", edition.ID)), "First finding")
		assert.Contains(t, get(fmt.Sprintf("?revision=%d", edition.ID)), "Ada · Lee")
		revisionsHTML := get("/revisions")
		assert.NotContains(t, revisionsHTML, "paper-publish-modal")
		assert.NotContains(t, revisionsHTML, root+"/commit/")
		selection := fmt.Sprintf("?revision=%d", edition.ID)
		for _, page := range []string{"/materials" + selection, "/verifications" + selection, "/discussions?commit=" + editionCommit, "/src/commit/" + editionCommit + "/materials/data/counts.csv"} {
			doc := NewHTMLParser(t, strings.NewReader(get(page)))
			AssertHTMLElement(t, doc, ".paper-version-selector", 0)
			assert.Equal(t, root+selection, doc.Find(`a[data-shortcut-keys="g h"]`).AttrOr("href", ""))
			assert.Equal(t, root+"/materials"+selection, doc.Find(`a[data-shortcut-keys="g c"]`).AttrOr("href", ""))
			assert.Equal(t, root+"/discussions?commit="+editionCommit, doc.Find(`a[data-shortcut-keys="g i"]`).AttrOr("href", ""))
		}
		assert.Contains(t, revisionsHTML, "Initial study")
		history := NewHTMLParser(t, strings.NewReader(revisionsHTML)).Find(".paper-timeline")
		assert.Equal(t, 2, history.Find(".paper-timeline-header relative-time").Length())
		assert.Equal(t, 1, history.Find(`a[href="`+root+selection+`"]`).Length())
		assert.NotContains(t, history.Text(), "v1")
		assert.NotContains(t, history.Text(), "v2")
		const comparePath = "/revisions/compare?from=1&to=2"
		AssertHTMLElement(t, NewHTMLParser(t, strings.NewReader(revisionsHTML)), `a[href="`+root+comparePath+`"]`, 1)
		comparison := NewHTMLParser(t, strings.NewReader(get(comparePath)))
		assert.Contains(t, comparison.Find(`[data-anchor-scope="original"]`).Text(), "First finding")
		assert.Contains(t, comparison.Find(`[data-anchor-scope="revised"]`).Text(), "Corrected finding")
		AssertHTMLElement(t, comparison, `[data-anchor-scope="original"] [data-paper-change]`, true)
		AssertHTMLElement(t, comparison, `[data-anchor-scope="revised"] [data-paper-change]`, true)
		for _, id := range []int64{edition.ID, published.ID} {
			AssertHTMLElement(t, comparison, fmt.Sprintf(`.paper-comparison-version a[href="%s/materials?revision=%d"]`, root, id), 1)
		}
		for _, query := range []string{"from=2&to=1", "from=1&to=99"} {
			ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/revisions/compare?"+query), http.StatusNotFound)
		}
		MakeRequest(t, NewRequest(t, "GET", root+comparePath), http.StatusNotFound)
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
		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))
		activity := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2?tab=activity&view=discussions"), http.StatusOK).Body)
		AssertHTMLElement(t, activity, `#activity-feed a[href="`+root+`/discussions/1"]`, 1)
		AssertHTMLElement(t, activity, "#activity-feed details", false)
		thread := get("/discussions/1")
		issuesHTML := get("/issues/1")
		assert.Contains(t, issuesHTML, "Were repeats included?")
		assert.Contains(t, issuesHTML, `href="`+root+`/issues/new"`)
		assert.Contains(t, thread, "Were repeats included?")
		assert.Contains(t, thread, `href="`+root+`/discussions">`)
		assert.NotContains(t, thread, `href="`+root+`/issues/new"`)
		assert.Contains(t, thread, "?paper_commit="+file.Commit.SHA+"#user-content-results")
		snapshotThread := NewHTMLParser(t, strings.NewReader(thread))
		assert.NotContains(t, issuesHTML, `name="return_to_discussion"`)
		commentForm := snapshotThread.Find("#comment-form")
		commentPath := commentForm.AttrOr("action", "")
		submitComment := func(content, status string) string {
			t.Helper()
			req := NewRequestWithValues(t, "POST", commentPath, map[string]string{
				"content": content, "status": status,
				"return_to_discussion": commentForm.Find(`input[name="return_to_discussion"]`).AttrOr("value", ""),
			})
			return test.RedirectURL(ctx.Session.MakeRequest(t, req, http.StatusOK))
		}
		replyLink := submitComment("Confirmed.", "close")
		assert.True(t, strings.HasPrefix(replyLink, root+"/discussions/1#issuecomment-"), replyLink)
		assert.Equal(t, root+"/discussions/1", submitComment("", "reopen"))
		require.NoError(t, queue.GetManager().FlushAll(t.Context(), 5*time.Second))
		feed := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/dashboard"), http.StatusOK).Body)
		AssertHTMLElement(t, feed, `#activity-feed a[href="`+replyLink+`"]`, 2)
		AssertHTMLElement(t, feed, `#activity-feed a[href^="`+root+`/issues/1"]`, false)
		assert.Equal(t, root+"?paper_commit="+file.Commit.SHA, snapshotThread.Find(`a[data-shortcut-keys="g h"]`).AttrOr("href", ""))
		assert.Empty(t, snapshotThread.Find(`a[href$="#signal-attestation"]`).Nodes)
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
		discussions := NewHTMLParser(t, strings.NewReader(get("/discussions")))
		passage := func(commit string) string {
			return discussions.Find(`a[href="` + root + `?paper_commit=` + commit + `#user-content-results"]`).Text()
		}
		assert.Contains(t, passage(published.Commit), " · results")
		assert.Contains(t, passage(file.Commit.SHA), "Manuscript snapshot · results")
		assert.NotContains(t, passage(file.Commit.SHA), file.Commit.SHA[:7])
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
		checkTopic := func(query string, want bool) {
			t.Helper()
			doc := NewHTMLParser(t, strings.NewReader(get("/discussions?"+query)))
			AssertHTMLElement(t, doc, `.paper-list-box a[href="`+threadURL+`"]`, want)
		}
		checkTopic("view=challenges", true)
		checkTopic("open_challenges=1&commit="+published.Commit, true)
		checkTopic("open_challenges=1&commit="+editionCommit, false)
		checkTopic("view=suggestions", false)
		post("/resolve", map[string]string{"version": "2"}, http.StatusBadRequest)
		post("/suggest", map[string]string{"original_text": "Corrected finding", "suggested_text": "Rechecked finding"}, http.StatusOK)
		checkTopic("view=suggestions", true)
		dashboard := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/dashboard"), http.StatusOK).Body)
		AssertHTMLElement(t, dashboard, `.dashboard-todo a[href="`+threadURL+`"]`, 1)
		var edit paper_model.SuggestedEdit
		found, err := db.GetEngine(t.Context()).Where("issue_id = ?", challenge.ID).Get(&edit)
		require.NoError(t, err)
		require.True(t, found)
		apply := fmt.Sprintf("/suggestions/%d/apply", edit.ID)
		applied := post(apply, nil, http.StatusOK)
		assert.Contains(t, applied, root+"?paper_commit=")
		assert.Equal(t, applied, post(apply, nil, http.StatusOK))
		checkTopic("view=suggestions", false)
		checkTopic("view=challenges", true)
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
		checkTopic("view=challenges", false)
		checkTopic("view=suggestions", true)
		original := fmt.Sprintf("?revision=%d", published.ID)
		for _, route := range []string{"discussions", "issues"} {
			doc := NewHTMLParser(t, strings.NewReader(get(fmt.Sprintf("/%s/%d", route, challenge.Index))))
			assert.Equal(t, root+original, doc.Find(`a[data-shortcut-keys="g h"]`).AttrOr("href", ""))
			assert.Equal(t, root+"/materials"+original, doc.Find(`a[data-shortcut-keys="g c"]`).AttrOr("href", ""))
			assert.Equal(t, root+"/discussions?commit="+published.Commit, doc.Find(`a[data-shortcut-keys="g i"]`).AttrOr("href", ""))
			assert.NotEmpty(t, doc.Find(`a[href="`+root+"/verifications"+original+`"]`).Nodes)
		}
		resolvedThread := NewHTMLParser(t, strings.NewReader(get(fmt.Sprintf("/discussions/%d", challenge.Index))))
		assert.Contains(t, resolvedThread.Find(fmt.Sprintf(`a[href="%s?revision=%d"]`, root, third.ID)).Text(), "Resolution")
		assert.NotEmpty(t, resolvedThread.Find(fmt.Sprintf(`a[href="%s/verifications?revision=%d"]`, root, third.ID)).Nodes)
		reportLink := fmt.Sprintf("%s/verifications%s&discussion_index=%d#signal-attestation", root, original, challenge.Index)
		assert.Equal(t, reportLink, resolvedThread.Find(`a[href$="#signal-attestation"]`).AttrOr("href", ""))
		for _, rev := range []int64{published.ID, third.ID} {
			doc := NewHTMLParser(t, strings.NewReader(get(fmt.Sprintf("/verifications?revision=%d&discussion_index=%d", rev, challenge.Index))))
			want := ""
			if rev == published.ID {
				want = strconv.FormatInt(challenge.Index, 10)
				assert.Equal(t, "challenged", doc.Find(`select[name="verdict"] option[selected]`).AttrOr("value", ""))
			}
			assert.Equal(t, want, doc.GetInputValueByName("discussion_index"))
		}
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

		empty := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/pulls"), http.StatusOK).Body)
		propose := root + "/_edit/" + createdRepo.DefaultBranch + "/paper.md?propose=true"
		AssertHTMLElement(t, empty, `.paper-empty a[href="`+propose+`"]`, 1)
		AssertHTMLElement(t, empty, "#issue-filters", 0)
		editor := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", propose), http.StatusOK).Body)
		AssertHTMLElement(t, editor, `input[name="commit_choice"][value="commit-to-new-branch"][checked]`, 1)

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
		pullURL := fmt.Sprintf("%s/pulls/%d", root, pr.Index)
		compareURL := pullURL + "/preview?view=compare"
		pending := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/pulls"), http.StatusOK).Body)
		AssertHTMLElement(t, pending, `#issue-list a[href="`+compareURL+`"]`, 1)
		previewHTML := ctx.Session.MakeRequest(t, NewRequest(t, "GET", compareURL), http.StatusOK).Body.String()
		assert.Contains(t, previewHTML, pullURL+"#revision-status")
		assert.Contains(t, previewHTML, "Acceptance updates the working draft only.")
		assert.NotContains(t, previewHTML, "review-box-button")
		conversation := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", pullURL), http.StatusOK).Body)
		AssertHTMLElement(t, conversation, `#revision-status a[href="`+compareURL+`"]`, 1)
		status := conversation.Find("#revision-status").Text()
		assert.Contains(t, status, "Acceptance updates the working draft only.")
		assert.Contains(t, status, "Manuscript Preview")
		assert.NotContains(t, status, "paper/manuscript")
		assert.NotContains(t, status, "No conflicts with base branch")
		assert.NotContains(t, status, "without conflicts")
		assert.Contains(t, previewHTML, "Manuscript preview passed all static checks.")
		previewPanes := NewHTMLParser(t, strings.NewReader(previewHTML))
		assert.Contains(t, previewPanes.Find(`[data-anchor-scope="head"]`).Text(), "Proposed revision")
		assert.Contains(t, previewPanes.Find(`[data-anchor-scope="base"]`).Text(), "Baseline section")
		AssertHTMLElement(t, previewPanes, `[data-anchor-scope="head"] [data-paper-change]`, true)
		AssertHTMLElement(t, previewPanes, `[data-anchor-scope="base"] [data-paper-change]`, true)

		changes := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", pullURL+"/files"), http.StatusOK).Body)
		AssertHTMLElement(t, changes, ".paper-change", 1)
		AssertHTMLElement(t, changes, ".blob-hunk, .lines-num, .diff-detail-stats, .lines-type-marker, #diff-commit-select", 0)
		assert.Contains(t, changes.Find(".paper-passage[data-side=left]").Text(), "Baseline section")
		assert.Contains(t, changes.Find(".paper-passage[data-side=right]").Text(), "Proposed revision")
		assert.NotContains(t, changes.Find(".file-link").Text(), "paper.md")
		AssertHTMLElement(t, changes, ".paper-passage img", 1)
		AssertHTMLElement(t, changes, ".review-box-button", 1)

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

		updated := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", pullURL+"/merge_box"), http.StatusOK).Body)
		AssertHTMLElement(t, updated, `#revision-status [data-kind="checks"][aria-expanded="true"]`, 1)
		assert.Contains(t, updated.Find("#revision-status").Text(), "missing-chart.png")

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
		policy := NewRequestWithJSON(t, "PATCH", apiRoot, &api.EditRepoOption{
			DefaultMergeStyle:  new("squash"),
			DefaultUpdateStyle: new("rebase"),
			AllowMergeUpdate:   new(false),
		}).AddTokenAuth(ctx.Token)
		ctx.Session.MakeRequest(t, policy, http.StatusOK)
		settingsPage := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/settings"), http.StatusOK).Body.String()
		assert.Contains(t, settingsPage, `name="releases_auto_publish_on_merge"`)
		assert.NotContains(t, settingsPage, "Enabled by user2.")
		assert.NotContains(t, settingsPage, `name="pulls_allow_`)
		assert.NotContains(t, settingsPage, `name="pulls_default_`)
		assert.NotContains(t, settingsPage, `name="default_target_branch"`)
		assert.NotContains(t, settingsPage, `name="trust_model"`)

		saveSettings := NewRequestWithValues(t, "POST", root+"/settings", map[string]string{
			"action":                         "advanced",
			"enable_code":                    "on",
			"enable_internal_tracker":        "on",
			"issues_creation_restriction":    "reader",
			"releases_auto_publish_on_merge": "on",
			"enable_pulls":                   "on",
			"pulls_creation_restriction":     "writer",
		})
		ctx.Session.MakeRequest(t, saveSettings, http.StatusOK)

		updatedSettings := ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/settings"), http.StatusOK).Body.String()
		assert.Contains(t, updatedSettings, "Enabled by user2.")
		saved := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", apiRoot).AddTokenAuth(ctx.Token), http.StatusOK), &api.Repository{})
		assert.Equal(t, "writer", saved.PullRequestsCreationRestriction)
		assert.Equal(t, "squash", saved.DefaultMergeStyle)
		assert.Equal(t, "rebase", saved.DefaultUpdateStyle)
		assert.False(t, saved.AllowMergeUpdate)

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

		previewURL := fmt.Sprintf("%s/pulls/%d/preview?view=compare", root, pr1.Index)
		preview := ctx.Session.MakeRequest(t, NewRequest(t, "GET", previewURL), http.StatusOK)
		assert.Contains(t, preview.Body.String(), "Automatic publishing is on.")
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

		for state, count := range map[string]int{"merged": 1, "closed": 1, "unmerged": 0, "open": 0} {
			list := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", root+"/pulls?state="+state), http.StatusOK).Body)
			AssertHTMLElement(t, list, `#issue-list a[href="`+previewURL+`"]`, count)
			assert.Equal(t, "1", list.doc.Find(`#issue-filters a[href="?state=merged"] span`).Text())
		}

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
			if publish && !private {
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
		newer := createPaper("paper-explore-newer", "Quantum Annealing Atlas", "[Bob Chen]", "Hamiltonian schedules for combinatorial search.", false, true)
		createPaper("paper-explore-draft", "Unpublished Climate Draft", "[Carol Wu]", "Draft climatology calibration notes.", false, false)
		createPaper("paper-explore-secret", "Classified Quantum Study", "[Eve Private]", "Confidential measurements.", true, true)

		// Distinguish published timestamps deterministically without sleeping, star the older paper, and add a topic.
		now := timeutil.TimeStampNow()
		for _, pub := range []struct {
			id int64
			at timeutil.TimeStamp
		}{{older.ID, now.Add(-120)}, {newer.ID, now.Add(-60)}} {
			_, err := db.GetEngine(t.Context()).Where("repo_id = ?", pub.id).Cols("published_unix").Update(&paper_model.Revision{PublishedUnix: pub.at})
			require.NoError(t, err)
			repo, err := repo_model.GetRepositoryByID(t.Context(), pub.id)
			require.NoError(t, err)
			require.NoError(t, paper.SyncPaperMetadata(t.Context(), repo, nil))
		}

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

		// Explore lists the same papers page by page for endless scrolling.
		defer test.MockVariableValue(&setting.UI.ExplorePagingNum, 1)()
		feedPage := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/explore"), http.StatusOK).Body)
		assert.Equal(t, "Quantum Annealing Atlas", strings.TrimSpace(feedPage.Find(".home-paper-list .name").Text()))
		feedPage = NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/explore"+feedPage.Find(".home-more-papers").AttrOr("href", "")), http.StatusOK).Body)
		assert.Equal(t, "Older Neural Nets", strings.TrimSpace(feedPage.Find(".home-paper-list .name").Text()))
		AssertHTMLElement(t, feedPage, ".home-more-papers", false)
		setting.UI.ExplorePagingNum = 20

		// The author's profile counts and hangs up published papers only, private ones for the owner alone.
		profile := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2"), http.StatusOK).Body)
		assert.Equal(t, "2", profile.Find(".profile-numbers strong").First().Text())
		assert.Equal(t, "Quantum Annealing Atlas", profile.Find(".profile-fruit").First().AttrOr("aria-label", ""))
		profile = NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2"), http.StatusOK).Body)
		assert.Equal(t, "3", profile.Find(".profile-numbers strong").First().Text())

		// Only papers with recent activity of other readers trend, completions match titles and authors.
		suggestions := func(query string) string {
			return MakeRequest(t, NewRequest(t, "GET", "/explore/suggestions?q="+query), http.StatusOK).Body.String()
		}
		assert.NotContains(t, suggestions(""), "Older Neural Nets", "the owner's own star does not count")
		require.NoError(t, db.Insert(t.Context(), &repo_model.Star{UID: 4, RepoID: older.ID}))
		assert.Contains(t, suggestions(""), "Older Neural Nets")
		assert.NotContains(t, suggestions(""), "Quantum Annealing Atlas")
		assert.Contains(t, suggestions("bob+chen"), "Quantum Annealing Atlas")
		assert.Contains(t, suggestions("benchmark"), "/explore/repos?q=benchmark-grid&topic=1")
		assert.NotContains(t, suggestions("quantum"), "Classified Quantum Study")
		assert.NotContains(t, suggestions("climate"), "Unpublished Climate Draft")
		assert.Contains(t, suggestions("org3"), `href="/org3"`)
		assert.NotContains(t, suggestions("privated_org"), `href="/privated_org"`)

		// Sort by moststars puts starred older paper first.
		starsExplore := MakeRequest(t, NewRequest(t, "GET", "/explore/repos?sort=moststars"), http.StatusOK).Body.String()
		assert.Contains(t, starsExplore, `href="?sort=moststars&amp;view=materials"`)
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
		ownerExplore := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/explore/repos?q=Quantum"), http.StatusOK).Body)
		assert.NotContains(t, ownerExplore.doc.Find("main").Text(), "Classified Quantum Study")

		landing := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK).Body)
		AssertHTMLElement(t, landing, `main a[href="/explore"]`, true)
		AssertHTMLElement(t, landing, ".dashboard-papers, .home-paper-list", false)
		assert.NotContains(t, landing.doc.Text(), "Classified Quantum Study")

		// Personal activity links to papers without showing branch or tag mechanics.
		dashboard := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK).Body)
		assert.Contains(t, dashboard.doc.Find(".dashboard-papers").Text(), "Classified Quantum Study")
		homeFeed := dashboard.doc.Find("#activity-feed")
		assert.Contains(t, homeFeed.Find(`a[href="/user2/paper-explore-secret"]`).Text(), "Classified Quantum Study")
		assert.Contains(t, homeFeed.Text(), "published revision")
		assert.NotContains(t, homeFeed.Text(), "pushed tag")
		assert.NotContains(t, homeFeed.Text(), "created branch")
		AssertHTMLElement(t, dashboard, "#activity-feed a.sha", false)

		// Every page has the same sidebar, with the user's own papers once signed in.
		const paperPage = "/user2/paper-explore-older"
		assert.Contains(t, NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", paperPage), http.StatusOK).Body).doc.Find("#sidebar .sidebar-papers").Text(), "Classified Quantum Study")
		signedOut := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", paperPage), http.StatusOK).Body)
		AssertHTMLElement(t, signedOut, "#sidebar", true)
		AssertHTMLElement(t, signedOut, ".sidebar-papers", false)
		AssertHTMLElement(t, signedOut, `.sidebar-sign-in a[href="/user/login?redirect_to=`+url.QueryEscape(paperPage)+`"]`, true)

		// Explore shows the same public published papers and topics to every visitor, trending ones first.
		for _, resp := range []*httptest.ResponseRecorder{
			MakeRequest(t, NewRequest(t, "GET", "/explore"), http.StatusOK),
			ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/explore"), http.StatusOK),
		} {
			home := NewHTMLParser(t, resp.Body).doc.Find("main").Text()
			assert.Contains(t, home, "Quantum Annealing Atlas")
			assert.Contains(t, home, "benchmark-grid")
			assert.NotContains(t, home, "Unpublished Climate Draft")
			assert.NotContains(t, home, "Classified Quantum Study")
			assert.Less(t, strings.Index(home, "Older Neural Nets"), strings.Index(home, "Quantum Annealing Atlas"))
		}
		oldFeed := MakeRequest(t, NewRequest(t, "GET", "/?view=latest&page=1"), http.StatusSeeOther)
		require.Equal(t, "/explore?view=latest&page=1", oldFeed.Header().Get("Location"))
		latest := MakeRequest(t, NewRequest(t, "GET", oldFeed.Header().Get("Location")), http.StatusOK).Body.String()
		assert.Less(t, strings.Index(latest, "Quantum Annealing Atlas"), strings.Index(latest, "Older Neural Nets"))

		// Unread notifications stand beside the papers once signed in, read ones are left out.
		signedInExplore := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/explore"), http.StatusOK).Body)
		AssertHTMLElement(t, signedInExplore, `.home-side a[href^="/user2/repo1/discussions/4"], .home-side a[href^="/user2/repo2/"]`, true)
		AssertHTMLElement(t, signedInExplore, `.home-side a[href^="/user2/repo1/pulls/2"]`, false)

		rev, err := paper_model.GetLatestPaperRevision(t.Context(), older.ID)
		require.NoError(t, err)
		require.Equal(t, 2, rev.EvidenceLevel)
		repoPath := "/user2/paper-explore-older"
		apiPath := "/api/v1/repos" + repoPath + "/paper"
		verifyURL := repoPath + "/verifications?revision=" + strconv.FormatInt(rev.ID, 10)
		for _, tag := range []string{rev.TagName, "paper-notes"} {
			require.NoError(t, db.Insert(t.Context(), &activities_model.Action{
				UserID: older.Owner.ID, ActUserID: older.Owner.ID, RepoID: older.ID,
				OpType: activities_model.ActionPushTag, RefName: "refs/tags/" + tag,
			}))
		}
		activity := func(view string) *HTMLDoc {
			t.Helper()
			return NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2?tab=activity&view="+view), http.StatusOK).Body)
		}
		timeline := activity("").Find("#activity-feed")
		assert.Contains(t, timeline.Find("details").Text(), "paper-notes")
		assert.NotContains(t, timeline.Text(), rev.TagName)
		published := activity("revisions")
		assert.Contains(t, published.Find("#activity-feed h3").Text(), "Older Neural Nets")
		assert.NotContains(t, published.Find("#activity-feed").Text(), "Classified Quantum Study")
		AssertHTMLElement(t, published, fmt.Sprintf(`#activity-feed a[href="%s?revision=%d"]`, repoPath, rev.ID), 1)
		AssertHTMLElement(t, published, "#activity-feed details", false)
		AssertHTMLElement(t, activity("commits"), "#activity-feed details[open] a.sha", true)
		t.Run("ReportSimulation", func(t *testing.T) {
			simulatePaperReports(t, apiPath, rev.ID)
		})
		reader := NewAPITestContext(t, "user4", "")
		guest := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", verifyURL), http.StatusOK).Body)
		AssertHTMLElement(t, guest, `.repo-header a[href="/user/login?redirect_to=`+url.QueryEscape(verifyURL)+`"]`, true)
		bookmarks := func(query string) *HTMLDoc {
			return NewHTMLParser(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", "/bookmarks"+query), http.StatusOK).Body)
		}
		saveForLater := func() {
			resp := reader.Session.MakeRequest(t, NewRequest(t, "POST", repoPath+"/bookmark?save_for_later=1"), http.StatusOK)
			AssertHTMLElement(t, NewHTMLParser(t, resp.Body), `a[href="/bookmarks"]`, true)
		}
		AssertHTMLElement(t, signedInExplore, `.home-paper-list [data-fetch-url="`+repoPath+`/bookmark?save_for_later=1"]`, true)
		saveForLater()
		AssertHTMLElement(t, bookmarks("?view=unread&q=neural"), `.paper-list-box a[href="`+repoPath+`"]`, true)
		AssertHTMLElement(t, bookmarks("?view=updated"), ".paper-list-box", false)
		AssertHTMLElement(t, bookmarks("?q=nonexistent"), ".paper-list-box", false)
		saved := NewHTMLParser(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", "/explore/repos"), http.StatusOK).Body)
		AssertHTMLElement(t, saved, `main a[href="/bookmarks"]`, true)
		readerPage := NewHTMLParser(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", repoPath), http.StatusOK).Body)
		AssertHTMLElement(t, bookmarks("?view=unread"), ".paper-list-box", false)
		AssertHTMLElement(t, readerPage, ".paper-toolbar > a[data-paper-discussion]", true)
		AssertHTMLElement(t, readerPage, `.paper-toolbar a[href*="/_edit/"]`, false)
		AssertHTMLElement(t, readerPage, `.paper-toolbar a[href$="#signal-endorsement"]`, true)
		t.Run("LegacySelfReported", func(t *testing.T) {
			const endpoint = "/attestations"
			opt := api.PaperSignalOption{Revision: rev.ID, Summary: "Earlier report", Verdict: "reproduced", EvidenceURL: "https://example.org/legacy-log"}
			require.NoError(t, db.Insert(t.Context(), &paper_model.Verification{RepoID: older.ID, RevisionID: rev.ID, UserID: 4, Kind: "attestation", Verdict: opt.Verdict, Summary: opt.Summary, EvidenceURL: opt.EvidenceURL, SelfReported: true, Relation: "unknown"}))
			read := func() {
				t.Helper()
				rows := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath+endpoint), http.StatusOK), &[]api.PaperSignal{})
				require.Len(t, *rows, 1)
				assert.True(t, (*rows)[0].SelfReported)
				assert.Equal(t, "unknown", (*rows)[0].Relation)
			}
			read()
			opt.Summary = "Updated archived report"
			edited := DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", apiPath+endpoint, opt).AddTokenAuth(reader.Token), http.StatusCreated), &api.PaperSignal{})
			assert.True(t, edited.SelfReported)
			assert.Equal(t, "unknown", edited.Relation)
			read()
			snapshot := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath), http.StatusOK), &api.PaperSnapshot{})
			require.NotNil(t, snapshot.ReportSummary)
			assert.EqualValues(t, 1, snapshot.ReportSummary.Reproduced)
			assert.Zero(t, snapshot.ReportSummary.Affiliated.Reproduced)
			MakeRequest(t, NewRequestf(t, "DELETE", "%s/revisions/%d/attestations/mine", apiPath, rev.ID).AddTokenAuth(reader.Token), http.StatusNoContent)
		})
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
		for _, view := range []string{"hot_unverified", "battle_tested"} {
			retired := MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/search?view="+view), http.StatusGone)
			assert.Contains(t, retired.Body.String(), "paper_view_retired")
		}
		assert.Contains(t, feed("materials"), older.Name)
		assert.NotContains(t, feed("challenges"), older.Name)
		send("/attestations", reader.Token, http.StatusCreated)
		assert.Contains(t, feed("materials"), older.Name)
		html := reader.Session.MakeRequest(t, NewRequest(t, "GET", verifyURL), http.StatusOK).Body.String()
		assert.Contains(t, html, "example.org/run/1")
		assert.NotContains(t, html, "paper-status-verified")
		discussURL := "/api/v1/repos" + repoPath + "/discussions"
		topic := DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", discussURL, api.CreateDiscussionOption{Commit: rev.CommitID, TopicType: "challenge", Title: "Check instrument repeatability"}).AddTokenAuth(reader.Token), http.StatusCreated), &api.Issue{})
		assert.Contains(t, feed("materials"), older.Name)
		assert.Contains(t, feed("challenges"), older.Name)
		signal.DiscussionID = 0
		signal.EvidenceURL = topic.HTMLURL
		signal.Verdict = "challenged"
		send("/attestations", reader.Token, http.StatusCreated)
		index := strconv.FormatInt(topic.Index, 10)
		edit := NewHTMLParser(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", verifyURL+"&tab=endorsement"), http.StatusOK).Body)
		assert.Equal(t, index, edit.GetInputValueByName("discussion_index"))
		existing := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", verifyURL+"&discussion_index="+index), http.StatusOK).Body)
		assert.Empty(t, existing.GetInputValueByName("discussion_index"))
		assert.Equal(t, "https://example.org/run/1", existing.GetInputValueByName("evidence_url"))
		assert.Equal(t, "reproduced", existing.Find(`select[name="verdict"] option[selected]`).AttrOr("value", ""))
		reader.Session.MakeRequest(t, NewRequestWithValues(t, "POST", repoPath+"/verifications", map[string]string{
			"kind": "attestation", "revision": strconv.FormatInt(rev.ID, 10), "verdict": "challenged", "summary": "Rechecked calibration", "discussion_index": index,
		}), http.StatusOK)
		assert.Contains(t, feed("materials"), older.Name)
		assert.Contains(t, feed("challenges"), older.Name)
		records := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath+"/attestations"), http.StatusOK), &[]api.PaperSignal{})
		require.Len(t, *records, 2)
		snapshot := func(query string) *api.PaperSnapshot {
			return DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath+query), http.StatusOK), &api.PaperSnapshot{})
		}
		pinned := snapshot("?paper_commit=" + rev.CommitID)
		require.NotNil(t, pinned.ReportSummary)
		assert.EqualValues(t, 1, pinned.ReportSummary.Reproduced)
		assert.EqualValues(t, 1, pinned.ReportSummary.Challenged)
		require.NotNil(t, pinned.ReportSummary.OpenChallenges)
		assert.EqualValues(t, 1, *pinned.ReportSummary.OpenChallenges)
		authorPath := fmt.Sprintf("%s/revisions/%d/authors/4", apiPath, rev.ID)
		byline := api.ConfirmPaperAuthorOption{Byline: "Alice Smith"}
		MakeRequest(t, NewRequestWithJSON(t, "PUT", authorPath, byline).AddTokenAuth(ctx.Token), http.StatusNoContent)
		assert.EqualValues(t, 1, snapshot("").ReportSummary.Endorsements)
		MakeRequest(t, NewRequestWithJSON(t, "PUT", authorPath, byline).AddTokenAuth(reader.Token), http.StatusNoContent)
		bound := snapshot("").ReportSummary
		assert.EqualValues(t, 0, bound.Endorsements)
		assert.EqualValues(t, 1, bound.AffiliatedEndorsements)
		assert.EqualValues(t, 1, bound.Affiliated.Challenged)
		assert.EqualValues(t, 1, bound.Challenged)
		MakeRequest(t, NewRequest(t, "DELETE", authorPath).AddTokenAuth(reader.Token), http.StatusNoContent)
		assert.EqualValues(t, 1, snapshot("").ReportSummary.AffiliatedEndorsements)
		MakeRequest(t, NewRequest(t, "DELETE", authorPath).AddTokenAuth(ctx.Token), http.StatusNoContent)
		assert.EqualValues(t, 1, snapshot("").ReportSummary.Endorsements)
		assert.Contains(t, reader.Session.MakeRequest(t, NewRequest(t, "GET", verifyURL), http.StatusOK).Body.String(), fmt.Sprintf("%s/discussions/%d", repoPath, topic.Index))
		restrictedToken := getTokenForLoggedInUser(t, reader.Session, auth_model.AccessTokenScopeWriteRepository)
		limited := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath).AddTokenAuth(restrictedToken), http.StatusOK), &api.PaperSnapshot{})
		assert.Nil(t, limited.ReportSummary.OpenChallenges)
		assert.Zero(t, limited.ReportSummary.Challenged)
		send("/attestations", restrictedToken, http.StatusForbidden)
		MakeRequest(t, NewRequestWithJSON(t, "POST", apiPath+"/attestations", api.PaperSignalOption{
			Revision: rev.ID, Summary: "Table 2", Verdict: "reproduced", EvidenceURL: "https://example.org/run/1", DiscussionID: topic.ID,
		}).AddTokenAuth(ctx.Token), http.StatusCreated)
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/repos"+repoPath, api.EditRepoOption{HasIssues: new(false)}).AddTokenAuth(ctx.Token), http.StatusOK)
		assert.NotContains(t, feed("challenges"), older.Name)
		dashboard = NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/dashboard"), http.StatusOK).Body)
		AssertHTMLElement(t, dashboard, `.dashboard-todo a[href="`+repoPath+"/discussions/"+index+`"]`, false)
		hidden := snapshot("").ReportSummary
		assert.Zero(t, hidden.Challenged)
		assert.Nil(t, hidden.OpenChallenges)
		visible := MakeRequest(t, NewRequest(t, "GET", apiPath+"/attestations?limit=1"), http.StatusOK)
		assert.Equal(t, "1", visible.Header().Get("X-Total-Count"))
		assert.NotContains(t, visible.Body.String(), "discussion_id")
		assert.Contains(t, feed("materials"), older.Name)
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/repos"+repoPath, api.EditRepoOption{HasIssues: new(true)}).AddTokenAuth(ctx.Token), http.StatusOK)
		assert.EqualValues(t, 1, snapshot("").ReportSummary.Challenged)
		MakeRequest(t, NewRequestWithJSON(t, "PUT", apiPath+"/bookmark", api.PaperBookmarkOption{Revision: rev.ID, Collection: "Methods"}).AddTokenAuth(reader.Token), http.StatusNoContent)
		saveForLater()
		assert.Contains(t, bookmarks("?q=methods").Find(".paper-list-box").Text(), "Methods")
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
		newFile := DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos"+repoPath+"/contents/materials/v2.csv", api.CreateFileOptions{
			ContentBase64: base64.StdEncoding.EncodeToString([]byte("sample,result\n1,42\n")),
		}).AddTokenAuth(ctx.Token), http.StatusCreated), &api.FileResponse{})
		v2 := DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", apiPath+"/revisions", api.PublishPaperRevisionOption{
			Commit: newFile.Commit.SHA, Title: "Corrected measurements",
		}).AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperRevision{})
		assert.Zero(t, snapshot("").ReportSummary.Total())
		AssertHTMLElement(t, bookmarks("?view=updated&q=methods"), `.paper-list-box a[href="`+repoPath+`?revision=`+strconv.FormatInt(rev.ID, 10)+`"]`, true)
		comparePath := repoPath + "/revisions/compare?from=1&to=2"
		AssertHTMLElement(t, bookmarks("?view=updated"), `.paper-list-box a[href="`+comparePath+`"]`, true)
		reader.Session.MakeRequest(t, NewRequest(t, "GET", comparePath), http.StatusOK)
		AssertHTMLElement(t, bookmarks("?view=updated"), ".paper-list-box", true)
		reader.Session.MakeRequest(t, NewRequest(t, "GET", repoPath), http.StatusOK)
		AssertHTMLElement(t, bookmarks("?view=updated"), ".paper-list-box", false)
		reader.Session.MakeRequest(t, NewRequestWithValues(t, "POST", repoPath+"/bookmark", map[string]string{
			"revision": strconv.FormatInt(rev.ID, 10), "collection": "Calibration",
		}), http.StatusOK)
		readingList := bookmarks("")
		assert.Contains(t, readingList.Find(".paper-list-box").Text(), "Older Neural Nets")
		assert.Contains(t, readingList.Find(".paper-list-box").Text(), "Read through the latest revision")
		assert.Contains(t, readingList.Find(".paper-list-box").Text(), "Calibration")
		assert.EqualValues(t, 2, snapshot("?revision="+strconv.FormatInt(rev.ID, 10)).ReportSummary.Total())
		assert.NotContains(t, feed("challenges"), older.Name)
		explore := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?view=latest"), http.StatusOK).Body)
		card := func(title string) string {
			return explore.doc.Find(`.flex-divided-list > .item:contains("` + title + `")`).Text()
		}
		assert.Less(t, strings.Index(explore.doc.Text(), "Quantum Annealing Atlas"), strings.Index(explore.doc.Text(), "Older Neural Nets"))
		AssertHTMLElement(t, explore, `input[name="sort"][value="size"]`, false)
		for _, sort := range []string{"alphabetically", "recentupdate"} {
			sorted := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/explore/repos?sort="+sort), http.StatusOK).Body).Find("main").Text()
			assert.Contains(t, sorted, "Older Neural Nets")
			assert.Less(t, strings.Index(sorted, "Older Neural Nets"), strings.Index(sorted, "Quantum Annealing Atlas"))
		}
		assert.Contains(t, card("Older Neural Nets"), "Updated")
		assert.NotContains(t, card("Quantum Annealing Atlas"), "Updated")
		retract := func(t *testing.T, token, reason string, status int) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/revisions/%d/retract", apiPath, v2.ID), api.RetractPaperOption{Reason: reason}).AddTokenAuth(token), status)
		}
		const reason = "Instrument calibration error"
		retract(t, reader.Token, reason, http.StatusForbidden)
		t.Run("ConcurrentRetractionRetries", func(t *testing.T) {
			for i := range 2 {
				t.Run(strconv.Itoa(i), func(t *testing.T) {
					t.Parallel()
					retract(t, ctx.Token, reason, http.StatusNoContent)
				})
			}
		})
		retract(t, ctx.Token, reason, http.StatusNoContent)
		retract(t, ctx.Token, "Different reason", http.StatusConflict)
		assert.NotContains(t, feed("challenges"), older.Name)
		snap := DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", apiPath), http.StatusOK), &api.PaperSnapshot{})
		assert.Equal(t, "retracted", snap.Status)
		comparison := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", comparePath), http.StatusOK).Body)
		panes := comparison.Find(".paper-comparison-version")
		assert.NotContains(t, panes.First().Text(), reason)
		assert.Contains(t, panes.Last().Text(), reason)
		assert.Equal(t, "retracted", snap.Lifecycle)
		assert.NotNil(t, snap.RetractedAt)
		assert.NotContains(t, feed("latest"), older.Name)
		assert.NotContains(t, feed("materials"), older.Name)
		signal.Revision = v2.ID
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
		defer test.MockVariableValue(&setting.AppVer, "test-version")()
		runClient := func(token string, args ...string) (string, int) {
			t.Helper()
			var stdout, stderr bytes.Buffer
			app := papercli.NewApp("test-version")
			app.Writer = &stdout
			app.ErrWriter = &stderr
			cmdArgs := append([]string{"ourfruit", "--url", strings.TrimRight(u.String(), "/"), "--token", token}, args...)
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

		runCLI := func(token string, args ...string) (string, int) {
			t.Helper()
			return runClient(token, append([]string{"paper"}, args...)...)
		}
		status, code := runClient("", "cli", "status", "--json")
		require.Equal(t, papercli.ExitOK, code, status)
		assert.Contains(t, status, `"authenticated": false`)
		status, code = runClient(ctx.Token, "cli", "status", "--json")
		require.Equal(t, papercli.ExitOK, code, status)
		assert.Contains(t, status, `"login": "user2"`)
		assert.NotContains(t, status, ctx.Token)
		assert.Contains(t, status, `"server_version": "test-version"`)

		createOut, code := runCLI(ctx.Token, "--json", "create", ctx.Reponame, "--title", "Agent Study", "--private", "--legacy")
		require.Equal(t, papercli.ExitOK, code)
		var createdRepo api.Repository
		require.NoError(t, json.Unmarshal([]byte(createOut), &createdRepo))

		fullName := "user2/" + ctx.Reponame
		require.Equal(t, fullName, createdRepo.FullName)
		cloned := filepath.Join(t.TempDir(), "clone")
		result, code := runClient(ctx.Token, "repo", "clone", fullName, cloned, "--json")
		require.Equal(t, papercli.ExitOK, code, result)
		assert.FileExists(t, filepath.Join(cloned, "paper.md"))
		config, err := os.ReadFile(filepath.Join(cloned, ".git", "config"))
		require.NoError(t, err)
		assert.NotContains(t, string(config), ctx.Token)
		assert.NotContains(t, string(config), "Authorization")
		assert.NotContains(t, result, ctx.Token)

		path := filepath.Join(t.TempDir(), "paper.md")
		source, code := runCLI(ctx.Token, "source", fullName, "--draft", "--output", path, "--json")
		require.Equal(t, papercli.ExitOK, code, source)
		var original, updated, branchUpd struct {
			SHA    string `json:"sha"`
			Commit string `json:"commit"`
		}
		require.NoError(t, json.Unmarshal([]byte(source), &original))
		require.NotEmpty(t, original.SHA)
		initial, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(initial), "Agent Study")
		const content = "---\ntitle: Agent Study\nauthors: [Ada, Agent]\nabstract: End-to-end CLI flow.\n---\n## Results\nV1 findings.\n"
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		result, code = runCLI(ctx.Token, "source", fullName, "--draft", "-o", path, "--json")
		require.Equal(t, papercli.ExitConflict, code, result)
		assert.Contains(t, result, "file_exists")
		result, code = runCLI(ctx.Token, "update", fullName, "--sha", original.SHA, "--file", path, "--json")
		require.Equal(t, papercli.ExitOK, code, result)
		require.NoError(t, json.Unmarshal([]byte(result), &updated))
		assert.NotEqual(t, original.SHA, updated.SHA)
		result, code = runCLI(ctx.Token, "update", fullName, "--sha", original.SHA, "--file", path, "--json")
		require.Equal(t, papercli.ExitFailed, code, result)
		assert.Contains(t, result, `"status": 422`)

		pubOut, code := runCLI(ctx.Token, "--json", "publish", "user2/"+ctx.Reponame, "--title", "Publish v1", "--request-id", "cli-publish-1")
		require.Equal(t, papercli.ExitOK, code)
		var v1 api.PaperRevision
		require.NoError(t, json.Unmarshal([]byte(pubOut), &v1))
		assert.Equal(t, "v1", v1.Version)

		assert.Equal(t, updated.Commit, v1.Commit)
		result, code = runCLI(ctx.Token, "source", fullName, "--version", "v1", "--force", "-o", path, "--json")
		require.Equal(t, papercli.ExitOK, code, result)
		assert.Contains(t, result, updated.SHA)
		download, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, content, string(download))
		saved, code := runCLI(ctx.Token, "bookmark", "save", fullName, "--version", "v1", "--collection", "Research", "--json")
		require.Equal(t, papercli.ExitOK, code, saved)
		list, code := runCLI(ctx.Token, "bookmark", "list", "--limit", "5", "--json")
		require.Equal(t, papercli.ExitOK, code, list)
		assert.Contains(t, list, fullName)
		assert.Contains(t, list, "Research")
		assert.Contains(t, list, `"last_read_version": 1`)
		removed, code := runCLI(ctx.Token, "bookmark", "remove", fullName, "--json")
		require.Equal(t, papercli.ExitOK, code, removed)
		list, code = runCLI(ctx.Token, "bookmark", "list", "--json")
		require.Equal(t, papercli.ExitOK, code, list)
		assert.NotContains(t, list, fullName)
		for _, cmd := range []string{"citations", "endorsements"} {
			rows, code := runCLI(ctx.Token, cmd, fullName, "--version", "v1", "--json")
			require.Equal(t, papercli.ExitOK, code, rows)
			assert.JSONEq(t, "[]", rows)
		}

		follow, code := runCLI(ctx.Token, "--json", "create", "user2/cli-replication", "--cite", fullName+"@v1", "--relation", "replicates", "--private")
		require.Equal(t, papercli.ExitOK, code, follow)
		assert.Contains(t, follow, "user2/cli-replication")
		report, code := runCLI(ctx.Token, "--json", "attest", fullName, "--version", "v1", "--verdict", "reproduced", "--summary", "Repeated the analysis", "--evidence", "https://example.org/run")
		require.Equal(t, papercli.ExitOK, code, report)
		var signal api.PaperSignal
		require.NoError(t, json.Unmarshal([]byte(report), &signal))
		assert.True(t, signal.SelfReported)
		rows, code := runCLI(ctx.Token, "attestations", fullName, "--version", "v1", "--verdict", "reproduced", "--json")
		require.Equal(t, papercli.ExitOK, code, rows)
		assert.Contains(t, rows, signal.Summary)
		_, code = runCLI(ctx.Token, "--json", "endorse", fullName, "--version", "v1", "--summary", "Self endorsement")
		assert.Equal(t, papercli.ExitAuth, code)
		feed, code := runCLI(ctx.Token, "--json", "feed", "--view", "latest")
		require.Equal(t, papercli.ExitOK, code)
		assert.NotContains(t, feed, fullName)

		getOut, code := runCLI(ctx.Token, "--json", "get", "user2/"+ctx.Reponame, "--version", "v1")
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, getOut, v1.Commit)
		getText, code := runCLI(ctx.Token, "get", fullName, "--version", "v1")
		require.Equal(t, papercli.ExitOK, code)
		assert.Contains(t, getText, "Reports: 1 reproduction, 0 challenge, 0 counterevidence")
		for range 2 {
			withdraw, code := runCLI(ctx.Token, "--json", "attest", fullName, "--version", "v1", "--withdraw")
			require.Equal(t, papercli.ExitOK, code, withdraw)
		}
		empty, code := runCLI(ctx.Token, "--json", "get", fullName, "--version", "v1")
		require.Equal(t, papercli.ExitOK, code)
		var afterWithdrawal api.PaperSnapshot
		require.NoError(t, json.Unmarshal([]byte(empty), &afterWithdrawal))
		require.NotNil(t, afterWithdrawal.ReportSummary)
		assert.Zero(t, afterWithdrawal.ReportSummary.Total())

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
		require.NoError(t, os.WriteFile(path, []byte(strings.ReplaceAll(content, "V1 findings.", "Updated findings.")), 0o600))
		result, code = runCLI(ctx.Token, "update", fullName, "--sha", updated.SHA, "--file", path, "--branch", createdRepo.DefaultBranch, "--new-branch", "agent-fix", "--json")
		require.Equal(t, papercli.ExitOK, code, result)
		require.NoError(t, json.Unmarshal([]byte(result), &branchUpd))
		require.NotEmpty(t, branchUpd.Commit)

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

		mergeOut, code := runCLI(ctx.Token, "--json", "pr", "merge", "user2/"+ctx.Reponame, strconv.FormatInt(pr.Index, 10), "--expect-head", branchUpd.Commit)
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
			return strings.TrimSpace(doc.Find(`a.label[href$="/paper-cite-origin/citations?tab=cited_by"]`).Text())
		}
		anon := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/citations?tab=cited_by"), http.StatusOK).Body)
		assert.Equal(t, "1", citedByCount(anon))
		assert.Equal(t, 1, anon.Find(".citation-list .citing-paper").Length())
		assert.Contains(t, anon.Find(".citation-list").Text(), "Follow Study")
		assert.NotContains(t, anon.Find(".cited-by").Text(), "Secret Study")
		assert.Equal(t, "1", anon.Find(".citation-total strong").Text())
		assert.Equal(t, "100%", anon.Find(`.citation-filter[data-relation="replicates"] .citation-percent`).Text())
		owner := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/citations"), http.StatusOK).Body)
		assert.Equal(t, "2", citedByCount(owner))
		graph := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/citations"), http.StatusOK).Body)
		assert.Equal(t, 2, graph.Find(".citation-node:not(.citation-node-external)").Length(), "private papers stay out of the graph")
		assert.Equal(t, 1, graph.Find(".citation-node-external").Length())
		assert.Equal(t, "https://doi.org/10.1000/external", graph.Find(".citation-node-external").AttrOr("href", ""))
		assert.Equal(t, 1, graph.Find(".citation-graph .citation-edge.citation-replicates").Length())
		assert.Equal(t, 1, graph.Find(`.citation-graph a[href$="#paper-external-2"]`).Length())
		mostCited := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2"), http.StatusOK).Body).doc.Find(".home-ranked").Text()
		assert.Contains(t, mostCited, "Origin Study")
		assert.Contains(t, mostCited, "Cited by 1")
		for _, suffix := range []string{"", "/citations?tab=references"} {
			doc := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-follow"+suffix), http.StatusOK).Body)
			refs := doc.Find(".paper-references li")
			require.Equal(t, 2, refs.Length())
			assert.Contains(t, refs.First().Text(), "Origin Study")
			assert.Equal(t, "https://doi.org/10.1000/external", refs.Last().Find("a").AttrOr("href", ""))
		}

		createPaper("paper-cite-other", "Independent study", "references:\n  - doi: https://doi.org/10.1000/EXTERNAL\n  - arxiv: 2301.12345v2\n", false)
		overlapURL := "/user2/paper-cite-follow/citations?tab=overlap"
		overlap := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", overlapURL), http.StatusOK).Body)
		require.Equal(t, 1, overlap.Find(".citation-match").Length())
		assert.Contains(t, overlap.Find(".citation-match").Text(), "Independent study")
		assert.Contains(t, overlap.Find(".citation-match-score").Text(), "33%")
		assert.Equal(t, "https://doi.org/10.1000/external", overlap.Find(".citation-match details a").AttrOr("href", ""))
		assert.NotContains(t, overlap.Find(".citation-overlap").Text(), "Secret Study")
		authorized := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", overlapURL), http.StatusOK).Body)
		require.Equal(t, 2, authorized.Find(".citation-match").Length())
		assert.Contains(t, authorized.Find(".citation-match").First().Text(), "Secret Study")
		assert.Contains(t, authorized.Find(".citation-match-score").First().Text(), "100%")
		onlyExternal := NewHTMLParser(t, MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-other/citations"), http.StatusOK).Body)
		assert.Equal(t, 2, onlyExternal.Find(".citation-node-external").Length())
		assert.Equal(t, 1, onlyExternal.Find(`a[href="https://arxiv.org/abs/2301.12345"]`).Length())

		sources := []api.PaperSource{{Paper: "user2/paper-cite-origin", Version: "v1", Relation: "cites"}, {DOI: "10.1000/second"}, {ArXiv: "2301.12345v2"}}
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/user/repos", map[string]any{
			"name": "paper-cite-fields", "auto_init": true, "paper_title": "Structured title", "paper_abstract": "Two groups.", "paper_references": sources,
		}).AddTokenAuth(ctx.Token), http.StatusCreated)
		snap := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/paper-cite-fields/paper").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperSnapshot{})
		assert.Equal(t, "Structured title", snap.Title)
		assert.Equal(t, "Two groups.", snap.Abstract)
		assert.Equal(t, sources, snap.References)

		origin := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/paper-cite-origin/paper").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperSnapshot{})
		require.Positive(t, origin.RevisionID)
		ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", "/repo/create", map[string]string{
			"uid": "2", "repo_name": "paper-cite-link", "paper_fields": "1",
			"paper_body": "Study [@test+p1] and [@test].", "cite_key": "test",
			"paper_title": "A study: follow-up", "paper_abstract": "Methods\n---\nResults",
			"cite": fmt.Sprintf("/user2/paper-cite-origin?revision=%d", origin.RevisionID), "cite_version": "", "cite_relation": "extends",
		}), http.StatusSeeOther)
		linked := DecodeJSON(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/paper-cite-link/paper").AddTokenAuth(ctx.Token), http.StatusOK), &api.PaperSnapshot{})
		assert.Equal(t, "A study: follow-up", linked.Title)
		linkedDoc := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-link"), http.StatusOK).Body)
		assert.Equal(t, "[1]", linkedDoc.Find(`.paper-manuscript a[href="#user-content-paper-ref-1-p1"]`).Text())
		assert.Equal(t, "[1]", linkedDoc.Find(`.paper-manuscript a[href="#user-content-paper-ref-1"]`).Text())
		assert.Equal(t, "Methods\n---\nResults", linked.Abstract)
		assert.Equal(t, []api.PaperSource{{Paper: "user2/paper-cite-origin", Version: "v1", Relation: "extends"}}, linked.References)

		createPage := NewHTMLParser(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/repo/create?cite=user2/paper-cite-origin&version=v1&relation=replicates"), http.StatusOK).Body)
		AssertHTMLElement(t, createPage, "input[name=auto_init], input[name=default_branch], input[name=object_format_name]", false)
		assert.Equal(t, "user2/paper-cite-origin", createPage.doc.Find(`input[name="cite"]`).AttrOr("value", ""))
		assert.Equal(t, "replicates", createPage.doc.Find("select[name=cite_relation] option[selected]").AttrOr("value", ""))
		ctx.Session.MakeRequest(t, NewRequestWithValues(t, "POST", "/repo/create", map[string]string{
			"uid": "2", "repo_name": "paper-cite-built",
			"cite": "user2/paper-cite-origin", "cite_version": "v1", "cite_relation": "replicates",
		}), http.StatusSeeOther)
		raw := "/user2/paper-cite-built/raw/branch/" + setting.Repository.DefaultBranch + "/"
		refs := ctx.Session.MakeRequest(t, NewRequest(t, "GET", raw+"references.yaml"), http.StatusOK).Body.String()
		assert.Contains(t, refs, "paper: user2/paper-cite-origin")
		assert.Contains(t, refs, "relation: replicates")
		assert.Empty(t, ctx.Session.MakeRequest(t, NewRequest(t, "GET", raw+"paper.md"), http.StatusOK).Body.String())

		// forks are removed: neither the web fork page nor the fork API exists any more
		ctx.Session.MakeRequest(t, NewRequest(t, "GET", "/user2/paper-cite-origin/fork"), http.StatusNotFound)
		ctx.Session.MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/paper-cite-origin/forks", map[string]any{}).AddTokenAuth(ctx.Token), http.StatusNotFound)
	})
}
