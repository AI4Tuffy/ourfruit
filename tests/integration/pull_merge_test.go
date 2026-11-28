// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	auth_model "github.com/AI4Tuffy/ourfruit/models/auth"
	issues_model "github.com/AI4Tuffy/ourfruit/models/issues"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	unit_model "github.com/AI4Tuffy/ourfruit/models/unit"
	"github.com/AI4Tuffy/ourfruit/models/unittest"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/git/gitcmd"
	"github.com/AI4Tuffy/ourfruit/modules/json"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	pull_service "github.com/AI4Tuffy/ourfruit/services/pull"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type MergeOptions struct {
	Style        repo_model.MergeStyle
	HeadCommitID string
	DeleteBranch bool
	Message      string
}

func testPullMerge(t *testing.T, session *TestSession, user, repo, pullNum string, mergeOptions MergeOptions) *httptest.ResponseRecorder {
	options := map[string]string{
		"do":                        string(mergeOptions.Style),
		"head_commit_id":            mergeOptions.HeadCommitID,
		"delete_branch_after_merge": util.Iif(mergeOptions.DeleteBranch, "on", ""),
		"merge_message_field":       mergeOptions.Message,
	}
	var resp *httptest.ResponseRecorder
	require.Eventually(t, func() bool {
		req := NewRequestWithValues(t, "POST", fmt.Sprintf("/%s/%s/pulls/%s/merge", user, repo, pullNum), options)
		resp = session.MakeRequest(t, req, NoExpectedStatus)
		return resp.Code == http.StatusOK
	}, 5*time.Second, 50*time.Millisecond, "Timed out waiting for pull merge to succeed")

	redirect := test.RedirectURL(resp)
	assert.Equal(t, fmt.Sprintf("/%s/%s/pulls/%s", user, repo, pullNum), redirect)

	pullNumInt, err := strconv.ParseInt(pullNum, 10, 64)
	assert.NoError(t, err)
	repository, err := repo_model.GetRepositoryByOwnerAndName(t.Context(), user, repo)
	assert.NoError(t, err)
	pull, err := issues_model.GetPullRequestByIndex(t.Context(), repository.ID, pullNumInt)
	assert.NoError(t, err)
	assert.True(t, pull.HasMerged)

	if mergeOptions.Message != "" {
		gitRepo, err := git.OpenRepository(t.Context(), repository)
		require.NoError(t, err)
		defer gitRepo.Close()
		commit, err := gitRepo.GetCommit(t.Context(), pull.MergedCommitID)
		require.NoError(t, err)
		assert.Contains(t, commit.CommitMessage.MessageRaw, mergeOptions.Message)
	}

	return resp
}

type pullMergeFormProps struct {
	DefaultMergeStyle string `json:"defaultMergeStyle"`
	CanMergeNow       bool   `json:"canMergeNow"`
	CanBypassMerge    bool   `json:"canBypassMerge"`
	MergeStyles       []struct {
		Name string `json:"name"`
	} `json:"mergeStyles"`
}

func parsePullMergeFormProps(t *testing.T, htmlDoc *HTMLDoc) pullMergeFormProps {
	t.Helper()
	var mergeForm pullMergeFormProps
	require.NoError(t, json.Unmarshal([]byte(htmlDoc.Find("[data-merge-form-props]").AttrOr("data-merge-form-props", "")), &mergeForm))
	require.NotEmpty(t, mergeForm.MergeStyles)
	return mergeForm
}

func TestPullSquashMergeEmpty(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, u *url.URL) {
		session := loginUser(t, "user1") // FIXME: don't use admin user for testing
		testEditFileToNewBranch(t, session, "user2", "repo1", "master", "pr-squash-empty", "README.md", "Hello, World (Edited)\n")
		resp := testPullCreate(t, session, "user2", "repo1", false, "master", "pr-squash-empty", "This is a pull title")

		elem := strings.Split(test.RedirectURL(resp), "/")
		assert.Equal(t, "pulls", elem[3])

		httpContext := NewAPITestContext(t, "user2", "repo1", auth_model.AccessTokenScopeWriteRepository)
		dstPath := t.TempDir()

		u.Path = httpContext.GitPath()
		u.User = url.UserPassword("user2", userPassword)

		t.Run("Clone", doGitClone(dstPath, u))
		doGitCheckoutBranch(dstPath, "-b", "pr-squash-empty", "remotes/origin/pr-squash-empty")(t)
		doGitCheckoutBranch(dstPath, "master")(t)
		_, _, err := gitcmd.NewCommand("cherry-pick").AddArguments("pr-squash-empty").
			WithDir(dstPath).
			RunStdString(t.Context())
		assert.NoError(t, err)

		doGitPushTestRepository(dstPath)(t)

		testPullMerge(t, session, elem[1], elem[2], elem[4], MergeOptions{
			Style:        repo_model.MergeStyleSquash,
			DeleteBranch: false,
		})
	})
}

func TestPullSquashMessage(t *testing.T) {
	onGiteaRun(t, func(t *testing.T, giteaURL *url.URL) {
		user2 := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		user2Session := loginUser(t, user2.Name)

		defer test.MockVariableValue(&setting.Repository.PullRequest.DefaultMergeMessageSize, 80)()

		repo, err := repo_service.CreateRepository(t.Context(), user2, user2, repo_service.CreateRepoOptions{
			Name:          "squash-message-test",
			Description:   "Test squash message",
			AutoInit:      true,
			Readme:        "Default",
			DefaultBranch: "main",
		})
		require.NoError(t, err)
		prUnit, err := repo.GetUnit(t.Context(), unit_model.TypePullRequests)
		require.NoError(t, err)
		prUnit.PullRequestsConfig().DefaultSquashMergeMessage = repo_model.SquashMergeMessageCommitMessages
		require.NoError(t, repo_service.UpdateRepositoryUnits(t.Context(), repo, []repo_model.RepoUnit{{
			RepoID: repo.ID,
			Type:   unit_model.TypePullRequests,
			Config: prUnit.PullRequestsConfig(),
		}}, nil))

		type commitInfo struct {
			userName      string
			commitMessage string
		}

		testCases := []struct {
			name            string
			commitInfos     []*commitInfo
			expectedMessage string
		}{
			{
				name: "Single-line messages",
				commitInfos: []*commitInfo{
					{
						userName:      user2.Name,
						commitMessage: "commit msg 1",
					},
					{
						userName:      user2.Name,
						commitMessage: "commit msg 2",
					},
				},
				expectedMessage: `* commit msg 1

* commit msg 2

`,
			},
			{
				name: "Multiple-line messages",
				commitInfos: []*commitInfo{
					{
						userName: user2.Name,
						commitMessage: `commit msg 1

Commit description.`,
					},
					{
						userName: user2.Name,
						commitMessage: `commit msg 2

- Detail 1
- Detail 2`,
					},
				},
				expectedMessage: `* commit msg 1

Commit description.

* commit msg 2

- Detail 1
- Detail 2

`,
			},
			{
				name: "Too long message",
				commitInfos: []*commitInfo{
					{
						userName:      user2.Name,
						commitMessage: `loooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooong message`,
					},
				},
				expectedMessage: "* looooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooooo...\n\n",
			},
			{
				name: "Test Co-authored-by",
				commitInfos: []*commitInfo{
					{
						userName:      user2.Name,
						commitMessage: "commit msg 1",
					},
					{
						userName:      "user4",
						commitMessage: "commit msg 2",
					},
				},
				expectedMessage: `* commit msg 1

* commit msg 2

---------

Co-authored-by: user4 <user4@example.com>
`,
			},
		}

		for tcNum, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				branchName := "test-branch-" + strconv.Itoa(tcNum)
				for infoIdx, info := range tc.commitInfos {
					createFileOpts := createFileInBranchOptions{
						CommitMessage:  info.commitMessage,
						CommitterName:  info.userName,
						CommitterEmail: util.Iif(info.userName != "", info.userName+"@example.com", ""),
						OldBranch:      util.Iif(infoIdx == 0, "main", branchName),
						NewBranch:      branchName,
					}
					testCreateFileInBranch(t, user2, repo, createFileOpts, map[string]string{"dummy-file-" + strconv.Itoa(infoIdx): "dummy content"})
				}
				resp := testPullCreateDirectly(t, user2Session, createPullRequestOptions{
					BaseRepoOwner: user2.Name,
					BaseRepoName:  repo.Name,
					BaseBranch:    repo.DefaultBranch,
					HeadBranch:    branchName,
					Title:         "Pull for " + branchName,
				})
				elems := strings.Split(test.RedirectURL(resp), "/")
				pullIndex, err := strconv.ParseInt(elems[4], 10, 64)
				assert.NoError(t, err)
				pullRequest := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, Index: pullIndex})
				squashMergeCommitMessage, err := pull_service.GetSquashMergeCommitMessages(t.Context(), pullRequest)
				assert.NoError(t, err)
				assert.Equal(t, tc.expectedMessage, squashMergeCommitMessage)
			})
		}

		t.Run("Repository default squash merge message", func(t *testing.T) {
			pullRequest := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, Index: 1})
			require.NoError(t, pullRequest.LoadIssue(t.Context()))
			pullRequest.Issue.Content = "PR description"
			pullRequest.BaseRepo = repo

			for style, expected := range map[repo_model.SquashMergeMessage]string{
				repo_model.SquashMergeMessageBlank:  "",
				repo_model.SquashMergeMessagePRBody: "PR description",
			} {
				prUnit.PullRequestsConfig().DefaultSquashMergeMessage = style
				msg, err := pull_service.GetSquashMergeCommitMessages(t.Context(), pullRequest)
				require.NoError(t, err)
				assert.Equal(t, expected, msg, style)
			}
		})

		t.Run("API squash merge without message uses repository default", func(t *testing.T) {
			token := getTokenForLoggedInUser(t, user2Session, auth_model.AccessTokenScopeWriteRepository)
			req := NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/%s/pulls/1/merge", user2.Name, repo.Name), map[string]string{"do": "squash"}).AddTokenAuth(token)
			MakeRequest(t, req, http.StatusOK)

			pullRequest := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, Index: 1})
			gitRepo, err := git.OpenRepository(t.Context(), repo)
			require.NoError(t, err)
			defer gitRepo.Close()
			commit, err := gitRepo.GetCommit(t.Context(), pullRequest.MergedCommitID)
			require.NoError(t, err)
			assert.Contains(t, commit.CommitMessage.MessageRaw, "Pull for test-branch-0 (#1)\n\n* commit msg 1\n\n* commit msg 2\n")
			assert.Contains(t, commit.CommitMessage.MessageRaw, "\nReviewed-on: ")
		})
	})
}
