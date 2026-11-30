// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package papercli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	api "github.com/AI4Tuffy/ourfruit/modules/structs"

	"github.com/urfave/cli/v3"
)

func newSignalCommand(attest bool) *cli.Command {
	name, path, usage := "endorse", "endorsements", "Endorse an immutable paper version"
	flags := []cli.Flag{&cli.StringFlag{Name: "version", Required: true, Usage: "Published version (v1, v2, ...)"}, &cli.StringFlag{Name: "summary", Required: true, Usage: "Reason for this record"}}
	if attest {
		name, path, usage = "attest", "attestations", "Record reproduction or challenge evidence"
		flags = append(flags, &cli.StringFlag{Name: "verdict", Required: true, Usage: "reproduced, challenged, or falsified"}, &cli.StringFlag{Name: "evidence", Usage: "Evidence URL"}, &cli.Int64Flag{Name: "discussion", Usage: "Anchored discussion ID"})
	}
	return &cli.Command{Name: name, Usage: usage, ArgsUsage: "<owner/repo>", Flags: flags, Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		owner, repo, err := requireOwnerRepo(cmd)
		if err != nil {
			return nil, "", err
		}
		client, err := clientFromCmd(cmd)
		if err != nil {
			return nil, "", err
		}
		rev, err := client.resolveVersion(ctx, owner, repo, cmd.String("version"))
		if err != nil {
			return nil, "", err
		}
		opt := api.PaperSignalOption{Revision: rev.ID, Summary: cmd.String("summary")}
		if attest {
			opt.Verdict = cmd.String("verdict")
			opt.EvidenceURL = cmd.String("evidence")
			opt.DiscussionID = cmd.Int64("discussion")
		}
		var out api.PaperSignal
		err = client.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/paper/%s", url.PathEscape(owner), url.PathEscape(repo), path), opt, &out)
		return &out, fmt.Sprintf("%s · %s · %s", rev.Version, out.Verdict, out.Summary), err
	})}
}

func newFeedCommand() *cli.Command {
	return &cli.Command{Name: "feed", Usage: "Discover public published papers", Flags: []cli.Flag{
		&cli.StringFlag{Name: "view", Value: "battle_tested", Usage: "battle_tested, hot_unverified, challenges, or latest"},
		&cli.StringFlag{Name: "min-evidence", Value: "L0", Usage: "L0, L1, or L2"},
		&cli.IntFlag{Name: "page", Value: 1, Usage: "Page number"},
	}, Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		client, err := clientFromCmd(cmd)
		if err != nil {
			return nil, "", err
		}
		q := url.Values{"view": {cmd.String("view")}, "min_evidence": {cmd.String("min-evidence")}, "page": {strconv.Itoa(cmd.Int("page"))}}
		var out api.SearchResults
		if err = client.doJSON(ctx, http.MethodGet, "/api/v1/repos/search?"+q.Encode(), nil, &out); err != nil {
			return nil, "", err
		}
		lines := make([]string, 0, len(out.Data))
		for _, repo := range out.Data {
			lines = append(lines, repo.FullName)
		}
		return out.Data, strings.Join(lines, "\n"), nil
	})}
}

func newPRReviewCommand() *cli.Command {
	return &cli.Command{Name: "review", Usage: "Review a same-repository revision request", ArgsUsage: "<owner/repo> <index>", Flags: []cli.Flag{
		&cli.StringFlag{Name: "event", Value: "COMMENT", Usage: "COMMENT, APPROVED, or REQUEST_CHANGES"},
		&cli.StringFlag{Name: "body", Required: true, Usage: "Review text"},
		&cli.StringFlag{Name: "commit", Usage: "Reviewed commit SHA"},
	}, Action: wrapAction(func(ctx context.Context, cmd *cli.Command) (any, string, error) {
		owner, repo, err := requireOwnerRepo(cmd)
		if err != nil {
			return nil, "", err
		}
		idx, err := requireIndexArg(cmd)
		if err != nil {
			return nil, "", err
		}
		c, err := clientFromCmd(cmd)
		if err != nil {
			return nil, "", err
		}
		opt := api.CreatePullReviewOptions{Event: api.ReviewStateType(strings.ToUpper(cmd.String("event"))), Body: cmd.String("body"), CommitID: cmd.String("commit")}
		var out api.PullReview
		err = c.doJSON(ctx, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/%s/pulls/%d/reviews", url.PathEscape(owner), url.PathEscape(repo), idx), opt, &out)
		return &out, out.HTMLURL, err
	})}
}
