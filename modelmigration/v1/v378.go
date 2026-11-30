// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package v1

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/AI4Tuffy/ourfruit/modelmigration/base"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
)

var paperCommitPattern = regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")

func StructurePaperDiscussionAnchors(_ context.Context, x base.EngineMigration) error {
	type PaperDiscussionAnchor struct {
		IssueID    int64  `xorm:"pk"`
		CommitID   string `xorm:"VARCHAR(64) INDEX NOT NULL"`
		Section    string `xorm:"TEXT"`
		AnchorKind string `xorm:"VARCHAR(16) NOT NULL"`
		TopicType  string `xorm:"VARCHAR(20) NOT NULL"`
	}
	if err := x.Sync(new(PaperDiscussionAnchor)); err != nil {
		return err
	}
	site, err := url.Parse(setting.AppURL)
	if err != nil {
		return err
	}
	sess := x.NewSession()
	defer sess.Close()
	if err := sess.Begin(); err != nil {
		return err
	}
	var cursor int64
	for {
		var rows []struct {
			ID                       int64
			Content, OwnerName, Name string
		}
		err := sess.Table("issue").Select("issue.id,issue.content,repository.owner_name,repository.name").Join("INNER", "repository", "repository.id=issue.repo_id").
			Where("issue.id > ? AND issue.is_pull = ? AND issue.content LIKE ?", cursor, false, "%?paper_commit=%>").Asc("issue.id").Limit(100).Find(&rows)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			cursor = r.ID
			body, footer := "", r.Content
			if pos := strings.LastIndex(r.Content, "\n\n<"); pos >= 0 {
				body, footer = r.Content[:pos], r.Content[pos+2:]
			}
			if !strings.HasPrefix(footer, "<") || !strings.HasSuffix(footer, ">") {
				continue
			}
			link, err := url.Parse(footer[1 : len(footer)-1])
			if err != nil || link.User != nil || !strings.EqualFold(link.Host, site.Host) || link.Scheme != site.Scheme || !strings.EqualFold(link.Path, strings.TrimSuffix(site.Path, "/")+"/"+r.OwnerName+"/"+r.Name) {
				continue
			}
			sha, ok := strings.CutPrefix(link.RawQuery, "paper_commit=")
			if !ok || !paperCommitPattern.MatchString(sha) {
				continue
			}
			kind := "section"
			switch {
			case link.Fragment == "":
				kind = "paper"
			case strings.HasPrefix(link.Fragment, "paper-table-"):
				kind = "table"
			case strings.HasPrefix(link.Fragment, "paper-figure-"):
				kind = "figure"
			}
			_, err = sess.Insert(&PaperDiscussionAnchor{IssueID: r.ID, CommitID: sha, Section: link.Fragment, AnchorKind: kind, TopicType: "discussion"})
			if err != nil {
				return err
			}
			if _, err = sess.Exec("UPDATE issue SET content = ? WHERE id = ?", body, r.ID); err != nil {
				return err
			}
		}
	}
	return sess.Commit()
}
