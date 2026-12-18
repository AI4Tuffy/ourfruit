// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"html/template"

	"github.com/AI4Tuffy/ourfruit/services/context"
)

type pullMergeBoxSection struct {
	StatusIcon       string
	StatusIconClass  string
	SectionTitle     template.HTML
	SectionDetails   []template.HTML
	FileNames        []string
	HasMoreFiles     bool
	ProgressSegments []statusCheckProgressSegment // drawn as a donut chart instead of the status icon
}

func (prInfo *pullRequestViewInfo) prepareMergeBoxClosedSection(ctx *context.Context) {
	section := &pullMergeBoxSection{SectionTitle: ctx.Locale.Tr("repo.pulls.closed_with_unmerged_commits")}
	if prInfo.issue.PullRequest.HasMerged {
		section.SectionTitle = ctx.Locale.Tr("repo.pulls.merged_success")
	} else if prInfo.IsPullRequestBroken {
		section.SectionDetails = []template.HTML{ctx.Locale.Tr("repo.pulls.cant_reopen_deleted_branch")}
	}
	prInfo.MergeBoxData.MergeSection = section
}

func (prInfo *pullRequestViewInfo) prepareMergeBoxSections(ctx *context.Context) {
	pull := prInfo.issue.PullRequest
	data := prInfo.MergeBoxData

	section := &pullMergeBoxSection{StatusIcon: "octicon-alert-fill", StatusIconClass: "tw-bg-grey-light"}
	switch {
	case prInfo.IsPullRequestBroken:
		section.StatusIcon, section.StatusIconClass, section.SectionTitle = "octicon-x", "tw-bg-red", ctx.Locale.Tr("repo.pulls.data_broken")
	case pull.IsFilesConflicted():
		section.SectionTitle, section.SectionDetails = ctx.Locale.Tr("repo.pulls.files_conflicted"), []template.HTML{ctx.Locale.Tr("repo.pulls.cannot_auto_merge_helper")}
		section.FileNames = pull.ConflictedFiles[:min(len(pull.ConflictedFiles), 10)]
		section.HasMoreFiles = len(pull.ConflictedFiles) > len(section.FileNames)
	case pull.IsChecking():
		section.StatusIcon, section.StatusIconClass = "", "ring-spinner"
		section.SectionTitle = ctx.Locale.Tr("repo.pulls.is_checking")
	case pull.IsAncestor():
		section.SectionTitle = ctx.Locale.Tr("repo.pulls.is_ancestor")
	case pull.IsUnrelated():
		section.StatusIcon, section.StatusIconClass, section.SectionTitle = "octicon-x", "tw-bg-red", ctx.Locale.Tr("repo.pulls.is_unrelated")
	case pull.IsEmpty():
		section.SectionTitle = ctx.Locale.Tr("repo.pulls.is_empty")
	case !pull.IsStatusMergeable():
		section.StatusIcon, section.StatusIconClass, section.SectionTitle = "octicon-x", "tw-bg-red", ctx.Locale.Tr("repo.pulls.merge_unavailable")
	case data.ShowUpdatePullInfo:
		section.SectionTitle = ctx.Locale.Tr("repo.pulls.outdated_with_base_branch")
		section.SectionDetails = []template.HTML{ctx.Locale.Tr("repo.paper.review_update_hint")}
	default:
		section = nil
	}
	data.MergeSection = section

	if prInfo.workInProgressPrefix != "" {
		data.WorkInProgressSection = &pullMergeBoxSection{
			StatusIcon: "octicon-pencil", StatusIconClass: "tw-bg-grey-light", SectionTitle: ctx.Locale.Tr("repo.pulls.cannot_merge_work_in_progress"),
			SectionDetails: []template.HTML{ctx.Locale.Tr("repo.pulls.no_merge_wip")},
		}
	}
	if len(data.mergeBlockers) > 0 {
		data.BlockedSection = &pullMergeBoxSection{
			StatusIcon: "octicon-alert-fill", StatusIconClass: "tw-bg-red", SectionTitle: ctx.Locale.Tr("repo.pulls.merging_is_blocked"),
			SectionDetails: data.mergeBlockers, FileNames: pull.ChangedProtectedFiles,
		}
	}
}
