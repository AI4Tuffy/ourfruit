// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package webhook

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AI4Tuffy/ourfruit/models/unittest"
	webhook_model "github.com/AI4Tuffy/ourfruit/models/webhook"
	"github.com/AI4Tuffy/ourfruit/modules/egress"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/test"
	webhook_module "github.com/AI4Tuffy/ourfruit/modules/webhook"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebhookDeliverAuthorizationHeader(t *testing.T) {
	assert.NoError(t, unittest.PrepareTestDatabase())

	done := make(chan struct{}, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/webhook", r.URL.Path)
		assert.Equal(t, "Bearer s3cr3t-t0ken", r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		done <- struct{}{}
	}))
	t.Cleanup(s.Close)

	hook := &webhook_model.Webhook{
		RepoID:      3,
		URL:         s.URL + "/webhook",
		ContentType: webhook_model.ContentTypeJSON,
		IsActive:    true,
		Type:        webhook_module.GITEA,
	}
	err := hook.SetHeaderAuthorization("Bearer s3cr3t-t0ken")
	assert.NoError(t, err)
	assert.NoError(t, webhook_model.CreateWebhook(t.Context(), hook))

	hookTask := &webhook_model.HookTask{
		HookID:         hook.ID,
		EventType:      webhook_module.HookEventPush,
		PayloadVersion: 2,
	}

	hookTask, err = webhook_model.CreateHookTask(t.Context(), hookTask)
	assert.NoError(t, err)
	assert.NotNil(t, hookTask)

	assert.NoError(t, Deliver(t.Context(), hookTask))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("waited to long for request to happen")
	}

	assert.True(t, hookTask.IsSucceed)
	assert.Equal(t, "******", hookTask.RequestInfo.Headers["Authorization"])
}

func TestWebhookDeliveryErrorType(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(stalled.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	timeoutClient := *webhookHTTPClient
	timeoutClient.Timeout = 50 * time.Millisecond
	restoreAllowList := test.MockVariableValue(&setting.Webhook.AllowedHostList, "")
	blockedClient := &http.Client{Transport: egress.NewWebhookPolicy().NewHTTPTransport()}
	restoreAllowList()

	for _, tc := range []struct {
		name      string
		client    *http.Client
		url       string
		errorType webhook_model.HookDeliveryError
	}{
		{"blocked", blockedClient, stalled.URL, webhook_model.HookDeliveryErrorBlocked},
		{"timeout", &timeoutClient, stalled.URL, webhook_model.HookDeliveryErrorTimeout},
		{"connection", webhookHTTPClient, closed.URL, webhook_model.HookDeliveryErrorConnection},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer test.MockVariableValue(&webhookHTTPClient, tc.client)()
			hook := &webhook_model.Webhook{RepoID: 3, URL: tc.url, ContentType: webhook_model.ContentTypeJSON, Events: `{}`, IsActive: true}
			require.NoError(t, webhook_model.CreateWebhook(t.Context(), hook))
			task, err := webhook_model.CreateHookTask(t.Context(), &webhook_model.HookTask{HookID: hook.ID, EventType: webhook_module.HookEventPush, PayloadVersion: 1})
			require.NoError(t, err)

			require.Error(t, Deliver(t.Context(), task))
			stored, err := webhook_model.GetHookTaskByID(t.Context(), task.ID)
			require.NoError(t, err)
			require.NotNil(t, stored.ResponseInfo)
			assert.Equal(t, tc.errorType, stored.ResponseInfo.ErrorType)
		})
	}
}
