// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"net/http"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modules/json"
)

const (
	ExitOK       = 0
	ExitError    = 1
	ExitUsage    = 2
	ExitAuth     = 3
	ExitNotFound = 4
	ExitConflict = 5
	ExitFailed   = 6
)

// CLIError represents a structured CLI failure with a stable exit code and retry hint.
type CLIError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Status    int    `json:"status,omitempty"`
	Retryable bool   `json:"retryable"`
	Exit      int    `json:"exit_code"`
}

func (e *CLIError) Error() string {
	return e.Message
}

func (e *CLIError) ExitCode() int {
	if e.Exit <= 0 {
		return ExitError
	}
	return e.Exit
}

type silentExitError struct {
	code int
}

func (e silentExitError) Error() string {
	return ""
}

func (e silentExitError) ExitCode() int {
	if e.code <= 0 {
		return ExitError
	}
	return e.code
}

// MapHTTPStatus translates a non-2xx HTTP response into a structured CLIError.
func MapHTTPStatus(status int, body []byte) *CLIError {
	apiCode, msg := extractHTTPError(body)
	if msg == "" {
		msg = http.StatusText(status)
	}
	switch status {
	case http.StatusBadRequest:
		return &CLIError{Code: "bad_request", Message: msg, Status: status, Exit: ExitUsage}
	case http.StatusUnauthorized:
		return &CLIError{Code: "unauthorized", Message: msg, Status: status, Exit: ExitAuth}
	case http.StatusForbidden:
		return &CLIError{Code: "forbidden", Message: msg, Status: status, Exit: ExitAuth}
	case http.StatusNotFound:
		return &CLIError{Code: "not_found", Message: msg, Status: status, Exit: ExitNotFound}
	case http.StatusGone:
		if apiCode == "paper_view_retired" {
			return &CLIError{Code: apiCode, Message: msg, Status: status, Exit: ExitUsage}
		}
		return &CLIError{Code: "gone", Message: msg, Status: status, Exit: ExitNotFound}
	case http.StatusConflict, http.StatusPreconditionFailed:
		return &CLIError{Code: "conflict", Message: msg, Status: status, Exit: ExitConflict}
	case http.StatusUnprocessableEntity:
		return &CLIError{Code: "validation_failed", Message: msg, Status: status, Exit: ExitFailed}
	case http.StatusTooManyRequests:
		return &CLIError{Code: "rate_limited", Message: msg, Status: status, Retryable: true, Exit: ExitError}
	default:
		if status >= 500 {
			return &CLIError{Code: "server_error", Message: msg, Status: status, Retryable: true, Exit: ExitError}
		}
		return &CLIError{Code: "http_error", Message: msg, Status: status, Exit: ExitError}
	}
}

func extractHTTPError(body []byte) (code, message string) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return "", ""
	}
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal([]byte(trimmed), &payload); err == nil {
		if payload.Message != "" {
			return payload.Code, payload.Message
		}
		if payload.Error != "" {
			return payload.Code, payload.Error
		}
	}
	return "", trimmed
}
