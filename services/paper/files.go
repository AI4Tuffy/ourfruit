// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"fmt"

	"github.com/AI4Tuffy/ourfruit/modules/git"
	"github.com/AI4Tuffy/ourfruit/modules/paperfile"
	"github.com/AI4Tuffy/ourfruit/modules/util"

	"go.yaml.in/yaml/v4"
)

func SplitFiles(meta Metadata, body string) (map[string]string, error) {
	details, err := yaml.Marshal(paperfile.Details{Title: meta.Title, Abstract: meta.Abstract, Keywords: meta.Keywords, Language: meta.Language, BodyFormat: meta.BodyFormat})
	if err != nil {
		return nil, err
	}
	refs, err := yaml.Marshal(meta.References)
	if err != nil {
		return nil, err
	}
	return map[string]string{paperfile.DetailsPath: string(details), paperfile.ReferencesPath: string(refs), ManuscriptPath: body}, nil
}

func manuscriptFiles(ctx context.Context, repo *git.Repository, commit *git.Commit, raw []byte, maxBytes int64) (Metadata, []byte, error) {
	var meta Metadata
	read := func(name string) ([]byte, error) {
		entry, err := commit.GetTreeEntryByPath(ctx, repo, name)
		if err != nil {
			return nil, err
		}
		if !entry.IsRegular() {
			return nil, util.ErrInvalidArgument
		}
		blob := entry.Blob(repo)
		if maxBytes > 0 && blob.Size(ctx) >= maxBytes {
			return nil, util.ErrInvalidArgument
		}
		return blob.GetBlobBytes(ctx, maxBytes)
	}
	data, err := read(paperfile.DetailsPath)
	if errors.Is(err, util.ErrNotExist) {
		if _, refErr := commit.GetTreeEntryByPath(ctx, repo, paperfile.ReferencesPath); !errors.Is(refErr, util.ErrNotExist) {
			meta.MultiFile = true
			return meta, raw, util.ErrInvalidArgument
		}
		body, err := ExtractManuscriptMetadata(raw, &meta)
		return meta, body, err
	}
	meta.MultiFile = true
	if err != nil {
		return meta, raw, err
	}
	refs, err := read(paperfile.ReferencesPath)
	if err != nil {
		return meta, raw, err
	}
	d, items, err := paperfile.Parse(data, refs)
	if err != nil {
		return meta, raw, err
	}
	meta.Title, meta.Abstract, meta.Keywords, meta.Language, meta.BodyFormat = d.Title, d.Abstract, d.Keywords, d.Language, d.BodyFormat
	for _, item := range items {
		ref := Reference(item)
		if !ref.CitationRelation().IsValid() {
			return meta, raw, util.ErrInvalidArgument
		}
		meta.References = append(meta.References, ref)
	}
	return meta, raw, nil
}

func (m *Metadata) LoadByline(ctx context.Context, repoID, revisionID int64) error {
	if !m.MultiFile && (revisionID != 0 || len(m.Authors) == 0) {
		return nil
	}
	authors, err := authorRows(ctx, repoID, revisionID)
	if err != nil {
		return fmt.Errorf("LoadByline: %w", err)
	}
	if !m.MultiFile && len(authors) == 0 {
		return nil
	}
	m.Authors = nil
	for _, a := range authors {
		if a.Accepted {
			m.Authors = append(m.Authors, a.Name)
		}
	}
	return nil
}
