// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package repo

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/AI4Tuffy/ourfruit/modules/markup/latex"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
	"github.com/AI4Tuffy/ourfruit/services/context"
	"github.com/AI4Tuffy/ourfruit/services/paper"
	repo_service "github.com/AI4Tuffy/ourfruit/services/repository"
)

func manuscriptForm(values url.Values) (paper.Metadata, int, error) {
	meta := paper.Metadata{
		Title:      strings.TrimSpace(values.Get("paper_title")),
		Abstract:   strings.TrimSpace(util.NormalizeStringEOL(values.Get("paper_abstract"))),
		BodyFormat: values.Get("paper_body_format"),
		Language:   strings.TrimSpace(values.Get("paper_language")),
	}
	for word := range strings.SplitSeq(strings.ReplaceAll(values.Get("paper_keywords"), "，", ","), ",") {
		if word = strings.TrimSpace(word); word != "" {
			meta.Keywords = append(meta.Keywords, word)
		}
	}
	if values.Has("paper_authors") {
		meta.Authors = []string{}
		for name := range strings.SplitSeq(util.NormalizeStringEOL(values.Get("paper_authors")), "\n") {
			if name = strings.TrimSpace(name); name != "" {
				meta.Authors = append(meta.Authors, name)
			}
		}
	}
	targets, versions, relations := values["cite"], values["cite_version"], values["cite_relation"]
	keys := values["cite_key"]
	if len(keys) == 0 {
		keys = make([]string, len(targets))
	}
	if len(keys) != len(targets) || len(versions) != len(targets) || len(relations) != len(targets) {
		return meta, 3, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_references")
	}
	for i, target := range targets {
		meta.References = append(meta.References, paper.Reference{CiteKey: strings.TrimSpace(keys[i]), Paper: strings.TrimSpace(target), Version: strings.TrimSpace(versions[i]), Relation: relations[i]})
	}
	if meta.Title == "" || strings.ContainsAny(meta.Title, "\r\n") || utf8.RuneCountInString(meta.Title) > 255 {
		return meta, 1, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_title")
	}
	switch meta.BodyFormat {
	case "markdown":
		meta.BodyFormat = ""
	case "", paper.BodyFormatLaTeX:
	default:
		return meta, 2, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_body_format")
	}
	return meta, 0, nil
}

func manuscriptFormBody(values url.Values, body string) string {
	// Multipart forms normalize textarea newlines to CRLF.
	if values.Get("paper_body_format") == paper.BodyFormatLaTeX {
		switch values.Get("paper_body_eol") {
		case "lf":
			return util.NormalizeStringEOL(body)
		case "crlf":
			return strings.ReplaceAll(util.NormalizeStringEOL(body), "\n", "\r\n")
		}
	}
	return body
}

func createManuscriptForm(ctx *context.Context, body string) (paper.Metadata, int, error) {
	meta, step, err := manuscriptForm(ctx.Req.PostForm)
	if err != nil {
		return meta, step, err
	}
	meta.Authors = []string{ctx.Doer.DisplayName()}
	meta, err = paper.ValidateManuscriptReferences(ctx, ctx.Doer, 0, meta, paper.Metadata{})
	if err != nil {
		return meta, 3, err
	}
	content, err := repo_service.InitialManuscript(meta, body)
	if err != nil {
		return meta, 1, err
	}
	if int64(len(content)) >= setting.UI.MaxDisplayFileSize || meta.BodyFormat == paper.BodyFormatLaTeX && len(body) > latex.MaxSourceSize {
		return meta, 2, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.editor.cannot_edit_too_large_file")
	}
	return meta, 0, nil
}

func splitDraft(ctx *context.Context) (*paper.Manuscript, error) {
	m, err := paper.ReadManuscript(ctx, ctx.Repo.GitRepo, ctx.Repo.Commit, setting.UI.MaxDisplayFileSize)
	if err != nil {
		return nil, err
	}
	if m.Invalid || m.TooLarge {
		return nil, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_files")
	}
	if err := m.Metadata.LoadByline(ctx, ctx.Repo.Repository.ID, 0); err != nil {
		return nil, err
	}
	return m, nil
}

func editSplitDraft(ctx *context.Context, old *paper.Manuscript, body string) (paper.Metadata, string, error) {
	meta, _, err := manuscriptForm(ctx.Req.PostForm)
	if err != nil {
		return meta, "", err
	}
	meta.Authors = old.Metadata.Authors
	meta, err = paper.ValidateManuscriptReferences(ctx, ctx.Doer, ctx.Repo.Repository.ID, meta, old.Metadata)
	if err != nil {
		return meta, "", err
	}
	body = manuscriptFormBody(ctx.Req.PostForm, body)
	if meta.BodyFormat != paper.BodyFormatLaTeX {
		body = util.NormalizeStringEOL(body)
	}
	if int64(len(body)) >= setting.UI.MaxDisplayFileSize || meta.BodyFormat == paper.BodyFormatLaTeX && len(body) > latex.MaxSourceSize {
		return meta, "", util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.editor.cannot_edit_too_large_file")
	}
	return meta, body, nil
}

func prepareManuscriptForm(ctx *context.Context, raw string) {
	if ctx.Repo.Commit != nil && ctx.Repo.TreePath == paper.ManuscriptPath {
		m, err := splitDraft(ctx)
		if err != nil {
			ctx.Data["NotEditableReason"] = ctx.Tr("repo.paper.invalid_files")
			return
		}
		if m.Metadata.MultiFile {
			ctx.Data["ManuscriptFields"] = m.Metadata
			ctx.Data["AccountByline"] = true
			ctx.Data["FileContent"] = string(m.Body)
			return
		}
	}
	meta, body, err := paper.SplitManuscriptForEdit(raw)
	if err != nil {
		ctx.Data["ManuscriptFormatWarning"] = true
		return
	}
	if strings.TrimSpace(meta.Title) == "" {
		meta.Title = ctx.Repo.Repository.Name
	}
	ctx.Data["ManuscriptFields"] = meta
	if raw != body && meta.BodyFormat != paper.BodyFormatLaTeX {
		body = strings.TrimPrefix(util.NormalizeStringEOL(body), "\n")
	}
	ctx.Data["FileContent"] = body
}

func submittedManuscript(ctx *context.Context, raw, body string) (string, error) {
	previous, previousBody, err := paper.SplitManuscriptForEdit(raw)
	if err != nil {
		return "", util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_details")
	}
	meta, _, err := manuscriptForm(ctx.Req.PostForm)
	if err != nil {
		return "", err
	}
	if !ctx.Req.PostForm.Has("paper_body_format") {
		meta.BodyFormat = previous.BodyFormat
	}
	meta, err = paper.ValidateManuscriptReferences(ctx, ctx.Doer, ctx.Repo.Repository.ID, meta, previous)
	if err != nil {
		return "", err
	}
	updated, err := paper.UpdateManuscriptMetadata(raw, meta)
	if err != nil {
		return "", err
	}
	header := strings.TrimSuffix(updated, previousBody)
	if header != "" && !strings.HasSuffix(header, "\n") {
		header += "\n"
	}
	if meta.BodyFormat == paper.BodyFormatLaTeX {
		body = manuscriptFormBody(ctx.Req.PostForm, body)
		// Browsers normalize textarea line endings even on metadata-only edits.
		if previous.BodyFormat == paper.BodyFormatLaTeX && util.NormalizeStringEOL(previousBody) == util.NormalizeStringEOL(body) {
			body = previousBody
		}
	} else {
		if previous.BodyFormat == paper.BodyFormatLaTeX || raw != previousBody && strings.HasPrefix(util.NormalizeStringEOL(previousBody), "\n") {
			header += "\n"
		}
		header, body = util.NormalizeStringEOL(header), util.NormalizeStringEOL(body)
	}
	content := header + body
	if int64(len(content)) >= setting.UI.MaxDisplayFileSize || meta.BodyFormat == paper.BodyFormatLaTeX && len(body) > latex.MaxSourceSize {
		return "", util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.editor.cannot_edit_too_large_file")
	}
	return content, nil
}
