// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"
	user_model "github.com/AI4Tuffy/ourfruit/models/user"
	"github.com/AI4Tuffy/ourfruit/modules/util"
)

const (
	citationGraphRings     = 3
	citationGraphRingLimit = 10
	citationExternalLimit  = 10

	// sizes in CSS pixels, the page scales the graph to fit
	citationNodeWidth  = 148
	citationNodeHeight = 60
	citationRingStep   = 188
	citationRingRatio  = 0.6 // rings are flattened because the cards are wider than tall
)

type CitationGraphNode struct {
	Index          int
	Repo           *repo_model.Repository
	ExternalSource string
	Link           string
	Title          string
	Authors        []string
	Ring           int // the number of citation links to the paper in the centre
	X, Y           int // the middle of the card

	angle, radius float64
	children      []*CitationGraphNode
}

type CitationGraphEdge struct {
	From, To   *CitationGraphNode // the citing and the cited paper
	Relation   paper_model.CitationRelation
	Path       string // SVG path data
	SourceLink string
	CrossLink  bool // runs between branches instead of outwards from the centre
}

type CitationGraph struct {
	Nodes             []*CitationGraphNode // the paper in the centre comes first
	Rings             []CitationGraphRing
	Edges             []*CitationGraphEdge
	Width, Height     int
	Truncated         bool
	HasExternal       bool
	ExternalTruncated bool
}

type CitationGraphRing struct{ RX, RY int }

// BuildCitationGraph collects the papers linked to repo that doer can read and lays them out in rings around it.
func BuildCitationGraph(ctx context.Context, doer *user_model.User, repo *repo_model.Repository) (*CitationGraph, error) {
	graph := &CitationGraph{}
	rings := map[int64]int{repo.ID: 0}
	ids := []int64{repo.ID}
	outermost := ids
	for ring := 1; ring <= citationGraphRings && len(outermost) > 0; ring++ {
		found, err := paper_model.FindCitationNeighbors(ctx, doer, outermost, ids, citationGraphRingLimit+1)
		if err != nil {
			return nil, fmt.Errorf("BuildCitationGraph: %w", err)
		}
		if len(found) > citationGraphRingLimit {
			found, graph.Truncated = found[:citationGraphRingLimit], true
		}
		for _, id := range found {
			rings[id] = ring
		}
		ids = append(ids, found...)
		outermost = found
	}

	repos, err := repo_model.GetRepositoriesMapByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("BuildCitationGraph: %w", err)
	}
	metas, err := paper_model.GetPaperMetadataByRepoIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("BuildCitationGraph: %w", err)
	}
	nodes := make(map[int64]*CitationGraphNode, len(ids))
	for _, id := range ids {
		node := &CitationGraphNode{Repo: repos[id], Link: repos[id].Link(), Title: repos[id].Name, Ring: rings[id]}
		if meta := metas[id]; meta != nil {
			node.Title, node.Authors = cmp.Or(meta.Title, node.Title), meta.Authors
		}
		graph.Nodes = append(graph.Nodes, node)
		nodes[id] = node
	}

	citations, err := paper_model.FindCitationsAmong(ctx, doer, ids)
	if err != nil {
		return nil, fmt.Errorf("BuildCitationGraph: %w", err)
	}
	// a revision can cite several versions of one paper, draw only the most specific relation
	slices.SortStableFunc(citations, func(a, b *paper_model.Citation) int {
		return cmp.Compare(slices.Index(paper_model.PaperCitationRelations, a.Relation), slices.Index(paper_model.PaperCitationRelations, b.Relation))
	})
	seen := make(map[[2]int64]bool, len(citations))
	for _, c := range citations {
		if key := [2]int64{c.RepoID, c.CitedRepoID}; !seen[key] {
			seen[key] = true
			graph.Edges = append(graph.Edges, &CitationGraphEdge{From: nodes[c.RepoID], To: nodes[c.CitedRepoID], Relation: c.Relation, SourceLink: fmt.Sprintf("%s?revision=%d#paper-source-%d", nodes[c.RepoID].Link, c.ReleaseID, c.CitedReleaseID)})
		}
	}
	external, err := paper_model.FindExternalCitationEdges(ctx, doer, ids, citationExternalLimit+1)
	if err != nil {
		return nil, fmt.Errorf("BuildCitationGraph: %w", err)
	}
	graph.addExternal(nodes, external)
	graph.layout()
	return graph, nil
}

func (g *CitationGraph) addExternal(papers map[int64]*CitationGraphNode, rows []*paper_model.ExternalCitationEdge) {
	works := make(map[string]*CitationGraphNode)
	for _, row := range rows {
		from := papers[row.RepoID]
		to := works[row.WorkKey]
		if to == nil {
			if len(works) == citationExternalLimit {
				g.ExternalTruncated = true
				continue
			}
			to = &CitationGraphNode{Ring: from.Ring + 1}
			if row.DOI != "" {
				to.ExternalSource, to.Title = "DOI", row.DOI
				to.Link = "https://doi.org/" + util.PathEscapeSegments(row.DOI)
			} else {
				to.ExternalSource, to.Title = "arXiv", row.ArXiv
				to.Link = "https://arxiv.org/abs/" + util.PathEscapeSegments(row.ArXiv)
			}
			works[row.WorkKey] = to
			g.Nodes = append(g.Nodes, to)
		}
		to.Ring = min(to.Ring, from.Ring+1)
		g.Edges = append(g.Edges, &CitationGraphEdge{From: from, To: to, Relation: paper_model.PaperCitationCites, SourceLink: fmt.Sprintf("%s?revision=%d#paper-external-%d", from.Link, row.RevisionID, row.Position)})
	}
	g.HasExternal = len(works) > 0
}

func (g *CitationGraph) HasRelation(relation paper_model.CitationRelation) bool {
	return slices.ContainsFunc(g.Edges, func(e *CitationGraphEdge) bool { return e.Relation == relation })
}

func (g *CitationGraph) layout() {
	for i, node := range g.Nodes {
		node.Index = i
	}
	parents := make(map[*CitationGraphNode]*CitationGraphNode, len(g.Nodes))
	for _, edge := range g.Edges {
		inner, outer := edge.From, edge.To
		if outer.ExternalSource != "" && inner.Ring >= outer.Ring {
			continue // external works are leaves of their closest citing paper
		}
		if inner.Ring > outer.Ring {
			inner, outer = outer, inner
		}
		if inner.Ring < outer.Ring && parents[outer] == nil {
			parents[outer] = inner
			inner.children = append(inner.children, outer)
		}
	}

	centre := g.Nodes[0]
	if len(centre.children) > 0 {
		centre.spread(-math.Pi*float64(centre.children[0].leaves())/float64(centre.leaves()), 2*math.Pi)
	}
	radius := g.placeRings()

	extent := radius
	if slices.ContainsFunc(g.Edges, func(e *CitationGraphEdge) bool {
		return e.From.Ring == len(g.Rings) && e.To.Ring == len(g.Rings)
	}) {
		extent += citationRingStep/2 + citationNodeWidth/4 + 4 // links within the outermost ring bend outside of it, more so because arrows stop at the card border
	}
	centreX := max(int(radius)+citationNodeWidth/2+1, int(extent))
	centreY := max(int(radius*citationRingRatio)+citationNodeHeight/2+1, int(extent*citationRingRatio))
	g.Width, g.Height = 2*centreX, 2*centreY
	for _, node := range g.Nodes {
		x, y := polar(node.angle, node.radius)
		node.X, node.Y = centreX+int(math.Round(x)), centreY+int(math.Round(y))
	}
	for _, edge := range g.Edges {
		from, to := edge.From, edge.To
		// the middle of the edge, also the control point that keeps it straight
		bendX, bendY := float64(from.X+to.X)/2, float64(from.Y+to.Y)/2
		edge.CrossLink = parents[from] != to && parents[to] != from
		if edge.CrossLink { // bend around the centre and the cards in between
			turn := math.Remainder(to.angle-from.angle, 2*math.Pi)
			between := (from.radius + to.radius) / 2
			if from.Ring == to.Ring {
				between += citationRingStep / 2
			}
			x, y := polar(from.angle+turn/2, between)
			bendX, bendY = 2*(float64(centreX)+x)-bendX, 2*(float64(centreY)+y)-bendY
		}
		dx, dy := bendX-float64(to.X), bendY-float64(to.Y)
		border := min((citationNodeWidth/2+2)/math.Abs(dx), (citationNodeHeight/2+2)/math.Abs(dy))
		edge.Path = fmt.Sprintf("M%d %dQ%.0f %.0f %.0f %.0f", from.X, from.Y, bendX, bendY, float64(to.X)+dx*border, float64(to.Y)+dy*border)
	}
}

func polar(angle, radius float64) (x, y float64) {
	return radius * math.Cos(angle), radius * math.Sin(angle) * citationRingRatio
}

func (n *CitationGraphNode) leaves() int {
	count := 0
	for _, child := range n.children {
		count += child.leaves()
	}
	return max(1, count)
}

// spread shares the sector among the children by how many papers they lead to.
func (n *CitationGraphNode) spread(start, sector float64) {
	share := sector / float64(n.leaves())
	for _, child := range n.children {
		width := share * float64(child.leaves())
		child.angle = start + width/2
		inner := min(width, math.Pi) // keeps a lone branch from wrapping around the centre
		child.spread(child.angle-inner/2, inner)
		start += width
	}
}

// placeRings widens each ring until its cards are clear of each other and returns the outermost radius.
func (g *CitationGraph) placeRings() (radius float64) {
	for ring := 1; ; ring++ {
		var cards []*CitationGraphNode
		for _, node := range g.Nodes {
			if node.Ring == ring {
				cards = append(cards, node)
			}
		}
		if len(cards) == 0 {
			break
		}
		radius += citationRingStep
		for ; cardsOverlap(cards, radius); radius += 10 {
		}
		for _, card := range cards {
			card.radius = radius
		}
		g.Rings = append(g.Rings, CitationGraphRing{RX: int(radius), RY: int(radius * citationRingRatio)})
	}
	return radius
}

func cardsOverlap(cards []*CitationGraphNode, radius float64) bool {
	const gap = 12
	for i, a := range cards {
		ax, ay := polar(a.angle, radius)
		for _, b := range cards[:i] {
			bx, by := polar(b.angle, radius)
			if math.Abs(ax-bx) < citationNodeWidth+gap && math.Abs(ay-by) < citationNodeHeight+gap {
				return true
			}
		}
	}
	return false
}
