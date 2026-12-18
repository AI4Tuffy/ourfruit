// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"html/template"

	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	"github.com/AI4Tuffy/ourfruit/modules/translation"
	"github.com/AI4Tuffy/ourfruit/services/context"
)

var autoMergeDisabledReasonTrKeys = map[string]string{
	"closed":               "repo.pulls.auto_merge_disabled_reason.closed",
	"pushed_by_non_writer": "repo.pulls.auto_merge_disabled_reason.pushed_by_non_writer",
	"base_changed":         "repo.pulls.auto_merge_disabled_reason.base_changed",
	"work_in_progress":     "repo.pulls.auto_merge_disabled_reason.work_in_progress",
}

func trAutoMergeDisabledReason(locale translation.Locale, reason string) template.HTML {
	if key, ok := autoMergeDisabledReasonTrKeys[reason]; ok {
		return locale.Tr(key)
	}
	return ""
}

type pullMergeForm struct {
	Style        repo_model.MergeStyle
	HeadCommitID string
	Bypass       bool
}

func (prInfo *pullRequestViewInfo) prepareMergeBoxForm(ctx *context.Context, cfg *repo_model.PullRequestsConfig) {
	pull := prInfo.issue.PullRequest
	data := prInfo.MergeBoxData
	if !data.hasPermToMerge || prInfo.IsPullRequestBroken || prInfo.workInProgressPrefix != "" || !pull.IsStatusMergeable() {
		return
	}

	var selected repo_model.MergeStyle
	for _, style := range []repo_model.MergeStyle{
		repo_model.MergeStyleMerge, repo_model.MergeStyleRebase, repo_model.MergeStyleRebaseMerge,
		repo_model.MergeStyleSquash, repo_model.MergeStyleFastForwardOnly,
	} {
		if !cfg.IsMergeStyleAllowed(style) {
			continue
		}
		if style == repo_model.MergeStyleFastForwardOnly {
			if pull.CommitsBehind > 0 {
				continue
			}
		} else if data.mergeSigningError != nil {
			continue
		}
		if selected == "" || style == cfg.DefaultMergeStyle {
			selected = style
		}
	}
	if selected == "" {
		if data.mergeSigningError != nil {
			data.mergeBlockers = append(data.mergeBlockers, ctx.Locale.Tr("repo.pulls.require_signed_wont_sign"))
		} else if !data.ShowUpdatePullInfo || !cfg.AllowFastForwardOnly {
			data.mergeBlockers = append(data.mergeBlockers, ctx.Locale.Tr("repo.pulls.no_merge_desc"))
		}
		return
	}
	if data.hasOverridableBlockers && !data.canBypassProtection {
		return
	}
	data.MergeForm = &pullMergeForm{
		Style: selected, HeadCommitID: prInfo.CompareInfo.HeadCommitID, Bypass: data.hasOverridableBlockers,
	}
}
