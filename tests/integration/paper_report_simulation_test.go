// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"testing"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/stretchr/testify/require"
)

func simulatePaperReports(t *testing.T, paperURL string, revisionID int64) {
	const accounts = 24
	tokens := make([]string, accounts)
	for i := range tokens {
		name := fmt.Sprintf("sim-reader-%02d", i+1)
		reader := &user_model.User{Name: name, Email: name + "@example.org"}
		require.NoError(t, user_model.CreateUser(t.Context(), reader, &user_model.Meta{}))
		key := &auth_model.AccessToken{UID: reader.ID, Name: "report simulation", Scope: auth_model.AccessTokenScopeWriteRepository}
		require.NoError(t, auth_model.NewAccessToken(t.Context(), key))
		tokens[i] = key.Token
	}

	feed := func(view string) []string {
		t.Helper()
		resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/search?q=paper-explore&view="+view), http.StatusOK)
		rows := DecodeJSON(t, resp, &api.SearchResults{})
		names := make([]string, 0, len(rows.Data))
		for _, row := range rows.Data {
			names = append(names, row.Name)
		}
		return names
	}
	submit := func(token, verdict string) {
		t.Helper()
		opt := api.PaperSignalOption{Revision: revisionID, Verdict: verdict, EvidenceURL: "https://example.org/shared-run", Summary: "Table 2, shared run"}
		MakeRequest(t, NewRequestWithJSON(t, "POST", paperURL+"/attestations", opt).AddTokenAuth(token), http.StatusCreated)
	}
	check := func(stage string, reproductions, counterexamples, endorsements int64) {
		t.Helper()
		resp := MakeRequest(t, NewRequest(t, "GET", paperURL), http.StatusOK)
		require.NotContains(t, resp.Body.String(), `"status":`)
		snap := DecodeJSON(t, resp, &api.PaperSnapshot{})
		require.Equal(t, "published", snap.Lifecycle)
		require.Empty(t, snap.Status)
		require.NotNil(t, snap.ReportSummary)
		require.Equal(t, reproductions, snap.ReportSummary.Reproduced)
		require.Zero(t, snap.ReportSummary.Challenged)
		require.Equal(t, counterexamples, snap.ReportSummary.Falsified)
		require.Zero(t, snap.ReportSummary.Affiliated.Total())
		require.Equal(t, endorsements, snap.ReportSummary.Endorsements)
		latest, materials, challenges := feed("latest"), feed("materials"), feed("challenges")
		want := []string{"paper-explore-newer", "paper-explore-older"}
		require.Equal(t, want, latest)
		require.Equal(t, want, materials)
		if counterexamples > 0 {
			require.Equal(t, []string{"paper-explore-older"}, challenges)
		} else {
			require.Empty(t, challenges)
		}
		t.Logf("simulation %s: reports=%d/%d/%d endorsements=%d latest=%v materials=%v challenges=%v lifecycle=%s",
			stage, snap.ReportSummary.Reproduced, snap.ReportSummary.Challenged, snap.ReportSummary.Falsified, snap.ReportSummary.Endorsements, latest, materials, challenges, snap.Lifecycle)
	}

	check("baseline", 0, 0, 0)
	for _, token := range tokens {
		opt := api.PaperSignalOption{Revision: revisionID, Summary: "Read the same table"}
		MakeRequest(t, NewRequestWithJSON(t, "POST", paperURL+"/endorsements", opt).AddTokenAuth(token), http.StatusCreated)
	}
	check("24 endorsements", 0, 0, accounts)
	submit(tokens[0], "reproduced")
	check("one reproduction", 1, 0, accounts)
	for _, token := range tokens[1:] {
		submit(token, "reproduced")
	}
	submit(tokens[0], "reproduced")
	check("24 reproductions and one retry", 24, 0, accounts)
	submit(tokens[0], "falsified")
	check("one changed to counterevidence", 23, 1, accounts)
	for _, token := range tokens[1:6] {
		submit(token, "falsified")
	}
	check("6 changed to counterevidence", 18, 6, accounts)
	for _, token := range tokens[6:] {
		submit(token, "falsified")
	}
	check("all changed to counterevidence", 0, 24, accounts)
	withdraw := fmt.Sprintf("%s/revisions/%d/attestations/mine", paperURL, revisionID)
	ownEndorsement := fmt.Sprintf("%s/revisions/%d/endorsements/mine", paperURL, revisionID)
	for _, token := range tokens {
		MakeRequest(t, NewRequest(t, "DELETE", ownEndorsement).AddTokenAuth(token), http.StatusNoContent)
		MakeRequest(t, NewRequest(t, "DELETE", withdraw).AddTokenAuth(token), http.StatusNoContent)
	}
	MakeRequest(t, NewRequest(t, "DELETE", withdraw).AddTokenAuth(tokens[0]), http.StatusNoContent)
	check("all withdrawn and one retry", 0, 0, 0)
}
