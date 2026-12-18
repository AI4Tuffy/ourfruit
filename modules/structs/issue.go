// Copyright 2016 The Gogs Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package structs

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/AI4Tuffy/ourfruit/modules/optional"

	"go.yaml.in/yaml/v4"
)

// StateType issue state type
type StateType string

const (
	// StateOpen pr is opened
	StateOpen StateType = "open"
	// StateClosed pr is closed
	StateClosed StateType = "closed"
)

// StateAll is a query parameter filter value, not a valid object state.
const StateAll = "all"

// PullRequestMeta PR info if an issue is a PR
type PullRequestMeta struct {
	HasMerged        bool       `json:"merged"`
	Merged           *time.Time `json:"merged_at"`
	IsWorkInProgress bool       `json:"draft"`
	HTMLURL          string     `json:"html_url"`
}

// RepositoryMeta basic repository information
type RepositoryMeta struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	FullName string `json:"full_name"`
}

// Issue represents an issue in a repository
type Issue struct {
	Anchor      *PaperAnchor  `json:"anchor,omitempty"`
	ID          int64         `json:"id"`
	URL         string        `json:"url"`
	HTMLURL     string        `json:"html_url"`
	Index       int64         `json:"number"`
	Poster      *User         `json:"user"`
	Title       string        `json:"title"`
	Body        string        `json:"body"`
	Ref         string        `json:"ref"`
	Attachments []*Attachment `json:"assets"`
	Labels      []*Label      `json:"labels"`
	// deprecated
	Assignee  *User      `json:"assignee"`
	Assignees []*User    `json:"assignees"`
	State     StateType  `json:"state"`
	IsLocked  bool       `json:"is_locked"`
	Comments  int        `json:"comments"`
	Created   time.Time  `json:"created_at"`
	Updated   time.Time  `json:"updated_at"`
	Closed    *time.Time `json:"closed_at"`
	Deadline  *time.Time `json:"due_date"`

	PullRequest *PullRequestMeta `json:"pull_request"`
	Repo        *RepositoryMeta  `json:"repository"`

	PinOrder int `json:"pin_order"`
	// The version of the issue content for optimistic locking
	ContentVersion int `json:"content_version"`
}

// CreateDiscussionOption starts a paper discussion, optionally anchored to a manuscript.
type CreateDiscussionOption struct {
	TopicType     string `json:"topic_type,omitempty"`
	OriginalText  string `json:"original_text,omitempty"`
	SuggestedText string `json:"suggested_text,omitempty"`
	Title         string `json:"title" binding:"Required;MaxSize(255)"`
	Body          string `json:"body"`
	Commit        string `json:"commit,omitempty"`
	Section       string `json:"section,omitempty"`
}

// CreateIssueOption options to create one issue
type CreateIssueOption struct {
	// required:true
	Title string `json:"title" binding:"Required"`
	Body  string `json:"body"`
	Ref   string `json:"ref"`
	// deprecated
	Assignee  string                   `json:"assignee"`
	Assignees []string                 `json:"assignees"`
	Deadline  optional.Option[*string] `json:"due_date,omitzero"`
	// list of label ids
	Labels []int64 `json:"labels"`
	Closed bool    `json:"closed"`
}

// EditIssueOption options for editing an issue
type EditIssueOption struct {
	Title string  `json:"title"`
	Body  *string `json:"body"`
	Ref   *string `json:"ref"`
	// deprecated
	Assignee  *string  `json:"assignee"`
	Assignees []string `json:"assignees"`
	State     *string  `json:"state"`
	// Deadline is the updated due date for the issue, use null or empty string to remove the deadline
	Deadline       optional.Option[*string] `json:"due_date,omitzero"`
	RemoveDeadline *bool                    `json:"unset_due_date"`
	// The current version of the issue content to detect conflicts during editing
	ContentVersion *int `json:"content_version"`
}

// IssueFormFieldType defines issue form field type, can be "markdown", "textarea", "input", "dropdown" or "checkboxes"
type IssueFormFieldType string

const (
	IssueFormFieldTypeMarkdown   IssueFormFieldType = "markdown"
	IssueFormFieldTypeTextarea   IssueFormFieldType = "textarea"
	IssueFormFieldTypeInput      IssueFormFieldType = "input"
	IssueFormFieldTypeDropdown   IssueFormFieldType = "dropdown"
	IssueFormFieldTypeCheckboxes IssueFormFieldType = "checkboxes"
)

// IssueFormField represents a form field
type IssueFormField struct {
	Type        IssueFormFieldType      `json:"type" yaml:"type"`
	ID          string                  `json:"id" yaml:"id"`
	Attributes  map[string]any          `json:"attributes" yaml:"attributes"`
	Validations map[string]any          `json:"validations" yaml:"validations"`
	Visible     []IssueFormFieldVisible `json:"visible,omitempty"`
}

func (iff IssueFormField) VisibleOnForm() bool {
	if len(iff.Visible) == 0 {
		return true
	}
	return slices.Contains(iff.Visible, IssueFormFieldVisibleForm)
}

func (iff IssueFormField) VisibleInContent() bool {
	if len(iff.Visible) == 0 {
		// we have our markdown exception
		return iff.Type != IssueFormFieldTypeMarkdown
	}
	return slices.Contains(iff.Visible, IssueFormFieldVisibleContent)
}

// IssueFormFieldVisible defines issue form field visible
type IssueFormFieldVisible string

const (
	IssueFormFieldVisibleForm    IssueFormFieldVisible = "form"
	IssueFormFieldVisibleContent IssueFormFieldVisible = "content"
)

// IssueTemplate represents an issue template for a repository
type IssueTemplate struct {
	Name      string                   `json:"name" yaml:"name"`
	Title     string                   `json:"title" yaml:"title"`
	About     string                   `json:"about" yaml:"about"` // Using "description" in a template file is compatible
	Labels    IssueTemplateStringSlice `json:"labels" yaml:"labels"`
	Assignees IssueTemplateStringSlice `json:"assignees" yaml:"assignees"`
	Ref       string                   `json:"ref" yaml:"ref"`
	Content   string                   `json:"content" yaml:"-"`
	Fields    []*IssueFormField        `json:"body" yaml:"body"`
	FileName  string                   `json:"file_name" yaml:"-"`
}

type IssueTemplateStringSlice []string

func (l *IssueTemplateStringSlice) UnmarshalYAML(value *yaml.Node) error {
	var labels []string
	if value.IsZero() {
		*l = labels
		return nil
	}
	switch value.Kind {
	case yaml.ScalarNode:
		str := ""
		err := value.Decode(&str)
		if err != nil {
			return err
		}
		for v := range strings.SplitSeq(str, ",") {
			if v = strings.TrimSpace(v); v == "" {
				continue
			}
			labels = append(labels, v)
		}
		*l = labels
		return nil
	case yaml.SequenceNode:
		if err := value.Decode(&labels); err != nil {
			return err
		}
		*l = labels
		return nil
	}
	return fmt.Errorf("cannot unmarshal %s into IssueTemplateStringSlice", value.ShortTag())
}

type IssueConfigContactLink struct {
	Name  string `json:"name" yaml:"name"`
	URL   string `json:"url" yaml:"url"`
	About string `json:"about" yaml:"about"`
}

type IssueConfig struct {
	BlankIssuesEnabled bool                     `json:"blank_issues_enabled" yaml:"blank_issues_enabled"`
	ContactLinks       []IssueConfigContactLink `json:"contact_links" yaml:"contact_links"`
}

// IssueTemplateType defines issue template type
type IssueTemplateType string

const (
	IssueTemplateTypeMarkdown IssueTemplateType = "md"
	IssueTemplateTypeYaml     IssueTemplateType = "yaml"
)

// Type returns the type of IssueTemplate, can be "md", "yaml" or empty for known
func (it IssueTemplate) Type() IssueTemplateType {
	if base := path.Base(it.FileName); base == "config.yaml" || base == "config.yml" {
		// ignore config.yaml which is a special configuration file
		return ""
	}
	if ext := path.Ext(it.FileName); ext == ".md" {
		return IssueTemplateTypeMarkdown
	} else if ext == ".yaml" || ext == ".yml" {
		return IssueTemplateTypeYaml
	}
	return ""
}

type PaperAnchor struct {
	Commit             string `json:"commit"`
	Section            string `json:"section,omitempty"`
	AnchorKind         string `json:"anchor_kind"`
	TopicType          string `json:"topic_type"`
	PassageURL         string `json:"passage_url"`
	ResolvedRevisionID int64  `json:"resolved_revision,omitempty"`
}

type PaperReportCounts struct {
	Reproduced int64 `json:"reproduced"`
	Challenged int64 `json:"challenged"`
	Falsified  int64 `json:"falsified"`
}

func (c PaperReportCounts) Total() int64 {
	return c.Reproduced + c.Challenged + c.Falsified
}

type PaperReportSummary struct {
	PaperReportCounts
	Affiliated             PaperReportCounts `json:"affiliated"`
	Endorsements           int64             `json:"endorsements"`
	AffiliatedEndorsements int64             `json:"affiliated_endorsements"`
	OpenChallenges         *int64            `json:"open_challenges,omitempty"`
}

type PaperSignalOption struct {
	DeclaredCoauthor bool   `json:"declared_coauthor,omitzero"`
	Revision         int64  `json:"revision" binding:"Required"`
	Summary          string `json:"summary" binding:"Required"`
	Verdict          string `json:"verdict,omitempty"`
	EvidenceURL      string `json:"evidence_url,omitempty"`
	DiscussionID     int64  `json:"discussion_id,omitzero"`
}

type PaperSignal struct {
	Relation string `json:"relation"`
	PaperSignalOption
	UserID       int64 `json:"user_id"`
	SelfReported bool  `json:"self_reported"`
}

type PaperBookmarkOption struct {
	Revision   int64  `json:"revision,omitempty"`
	Collection string `json:"collection,omitempty"`
}
type PaperBookmark struct {
	Repository      string `json:"repository"`
	Collection      string `json:"collection"`
	LastReadVersion int    `json:"last_read_version"`
	LatestVersion   int    `json:"latest_version"`
}
type RetractPaperOption struct {
	Reason string `json:"reason" binding:"Required"`
}
