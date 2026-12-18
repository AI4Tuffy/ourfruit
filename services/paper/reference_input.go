// Copyright 2026 The ourfruit Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	access_model "github.com/AI4Tuffy/ourfruit/models/perm/access"
	"github.com/AI4Tuffy/ourfruit/models/unit"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/citationid"
	"github.com/AI4Tuffy/ourfruit/modules/paperfile"
	"github.com/AI4Tuffy/ourfruit/modules/setting"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

// A copied paper link contains a revision ID, while the version field is a display number.
func parseReferenceInput(ctx context.Context, doer *user_model.User, repoID int64, ref Reference) (Reference, error) {
	target := strings.TrimSpace(ref.Paper)
	if doi := citationid.NormalizeDOI(target); doi != "" {
		return Reference{DOI: doi}, nil
	}
	if id := citationid.NormalizeArXiv(target); id != "" {
		return Reference{ArXiv: id}, nil
	}
	ref.Version = strings.TrimSpace(ref.Version)
	relation := ref.CitationRelation()
	if !relation.IsValid() {
		return Reference{}, util.ErrInvalidArgument
	}
	ref.Relation = string(relation)
	link, err := url.Parse(target)
	if err != nil || link.User != nil || link.Opaque != "" {
		return Reference{}, util.ErrInvalidArgument
	}
	name := link.Path
	if link.IsAbs() || link.Host != "" {
		root, err := url.Parse(setting.AppURL)
		if err != nil || !strings.EqualFold(link.Host, root.Host) || (link.Scheme != "http" && link.Scheme != "https") {
			return Reference{}, util.ErrInvalidArgument
		}
	}
	if strings.HasPrefix(name, "/") {
		var ok bool
		name, ok = strings.CutPrefix(name, setting.AppSubURL+"/")
		if !ok {
			return Reference{}, util.ErrInvalidArgument
		}
	}
	ref.Paper = strings.TrimSuffix(name, "/")
	if strings.Count(ref.Paper, "/") != 1 || link.Query().Has("draft") || link.Query().Has("paper_commit") {
		return Reference{}, util.ErrInvalidArgument
	}
	repo, revision, err := ResolveReference(ctx, ref)
	if err != nil {
		return Reference{}, err
	}
	if repo.ID == repoID || !access_model.CheckRepoUnitUser(ctx, repo, doer, unit.TypeCode) {
		return Reference{}, util.ErrNotExist
	}
	if link.Query().Has("revision") {
		id, err := strconv.ParseInt(link.Query().Get("revision"), 10, 64)
		if err != nil || id <= 0 {
			return Reference{}, util.ErrInvalidArgument
		}
		selected, err := paper_model.ResolvePaperRevision(ctx, repo.ID, id)
		if err != nil {
			return Reference{}, err
		}
		if ref.Version != "" && selected.ID != revision.ID {
			return Reference{}, util.ErrInvalidArgument
		}
		revision = selected
	}
	ref.Paper = repo.FullName()
	ref.Version = FormatVersion(revision.Version)
	return ref, nil
}

var citationKey = paperfile.CitationKey

func ValidateManuscriptReferences(ctx context.Context, doer *user_model.User, repoID int64, meta, old Metadata) (Metadata, error) {
	saved := make(map[Reference]Reference, len(old.References))
	for _, ref := range old.References {
		input := Reference{Paper: util.IfZero(ref.DOI, ref.Paper), Version: ref.Version, Relation: string(ref.CitationRelation())}
		if ref.ArXiv != "" {
			input.Paper = "arXiv:" + ref.ArXiv
		}
		saved[input] = ref
	}
	refs := make([]Reference, 0, len(meta.References))
	keys := make(map[string]bool)
	for i, input := range meta.References {
		key := input.CiteKey
		if key != "" {
			if !citationKey.MatchString(key) || keys[key] {
				return meta, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_cite_key", i+1)
			}
			keys[key] = true
			input.CiteKey = ""
		}
		// Editing the text must preserve historical sources even if they are no longer public.
		ref, unchanged := saved[input]
		if !unchanged {
			var err error
			ref, err = parseReferenceInput(ctx, doer, repoID, input)
			if errors.Is(err, util.ErrNotExist) || errors.Is(err, util.ErrInvalidArgument) {
				return meta, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.invalid_reference", i+1)
			}
			if err != nil {
				return meta, err
			}
		}
		ref.CiteKey = key
		refs = append(refs, ref)
	}
	if number, first := duplicateReference(refs); first != 0 {
		return meta, util.ErrorWrapTranslatable(util.ErrInvalidArgument, "repo.paper.duplicate_reference", number, first)
	}
	meta.References = refs
	return meta, nil
}

// A manuscript may explicitly compare editions. Only identical editions are duplicates.
func duplicateReference(refs []Reference) (number, first int) {
	type edition struct{ work, version string }
	seen := make(map[edition]int, len(refs))
	for i, ref := range refs {
		var id edition
		if ref.Paper == "" {
			id.work, id.version = citationid.ExternalIdentity(ref.DOI, ref.ArXiv)
			if id.work == "" {
				continue
			}
		} else {
			id.work = "site:" + strings.ToLower(strings.TrimSpace(ref.Paper))
			id.version = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ref.Version)), "v")
		}
		if first := seen[id]; first != 0 {
			return i + 1, first
		}
		seen[id] = i + 1
	}
	return 0, 0
}
