// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package structs

const DefaultCLISite = "https://ourfruit.org"

type CLIInfo struct {
	NoReplyAddress   string `json:"no_reply_address,omitempty"`
	OAuthClientID    string `json:"oauth_client_id,omitempty"`
	Name             string `json:"name"`
	Command          string `json:"command"`
	APIVersion       string `json:"api_version"`
	ServerVersion    string `json:"server_version"`
	HTMLURL          string `json:"html_url"`
	DocumentationURL string `json:"documentation_url"`
	LatestReleaseURL string `json:"latest_release_url,omitempty"`
}

type CLIRelease struct {
	Version      string     `json:"version"`
	HTMLURL      string     `json:"html_url"`
	ChecksumsURL string     `json:"checksums_url"`
	Assets       []CLIAsset `json:"assets"`
}

type CLIAsset struct {
	Name               string `json:"name"`
	OS                 string `json:"os"`
	Arch               string `json:"arch"`
	Size               int64  `json:"size"`
	SHA256             string `json:"sha256"`
	BrowserDownloadURL string `json:"browser_download_url"`
}
