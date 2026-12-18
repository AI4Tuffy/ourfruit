// Copyright 2026 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package paper

import (
	"fmt"
	"testing"

	paper_model "github.com/AI4Tuffy/ourfruit/models/paper"
	repo_model "github.com/AI4Tuffy/ourfruit/models/repo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCitationGraphLayout(t *testing.T) {
	rings := []int{0, 1, 1, 2, 2}
	graph := &CitationGraph{}
	for i, ring := range rings {
		graph.Nodes = append(graph.Nodes, &CitationGraphNode{Repo: &repo_model.Repository{ID: int64(i)}, Ring: ring})
	}
	for _, link := range [][2]int64{{1, 0}, {0, 2}, {2, 1}, {3, 1}, {4, 1}} {
		graph.Edges = append(graph.Edges, &CitationGraphEdge{From: graph.Nodes[link[0]], To: graph.Nodes[link[1]]})
	}
	graph.layout()

	centre := graph.Nodes[0]
	assert.Equal(t, [2]int{graph.Width / 2, graph.Height / 2}, [2]int{centre.X, centre.Y})
	assert.Equal(t, []CitationGraphRing{{RX: 188, RY: 112}, {RX: 376, RY: 225}}, graph.Rings)
	assert.Equal(t, centre.X+188, graph.Nodes[1].X, "the first link points right")
	assert.Equal(t, centre.X-188, graph.Nodes[2].X)
	for _, outer := range graph.Nodes[3:] {
		assert.Greater(t, outer.X, centre.X, "papers sit behind the one they link through")
	}
	assert.Equal(t, "M639 256Q545 256 527 256", graph.Edges[0].Path, "the arrow stops at the card")
	assert.NotContains(t, graph.Edges[2].Path, "Q451 256", "links within a ring bend around the centre")
}

func TestCitationGraphCrowdedRing(t *testing.T) {
	graph := &CitationGraph{Nodes: []*CitationGraphNode{{Repo: &repo_model.Repository{}}}}
	for id := range int64(citationGraphRingLimit) {
		graph.Nodes = append(graph.Nodes, &CitationGraphNode{Repo: &repo_model.Repository{ID: id + 1}, Ring: 1})
		graph.Edges = append(graph.Edges, &CitationGraphEdge{From: graph.Nodes[id+1], To: graph.Nodes[0]})
	}
	graph.Edges = append(graph.Edges, &CitationGraphEdge{From: graph.Nodes[1], To: graph.Nodes[2]})
	graph.layout()
	assert.Greater(t, graph.Rings[0].RX, citationRingStep)
	assert.Greater(t, graph.Width/2, graph.Rings[0].RX+citationRingStep/2, "links within the outermost ring are not cut off")
	assert.False(t, cardsOverlap(graph.Nodes[1:], graph.Nodes[1].radius))
}

func TestCitationGraphExternal(t *testing.T) {
	centre := &CitationGraphNode{Repo: &repo_model.Repository{ID: 1}}
	graph := &CitationGraph{Nodes: []*CitationGraphNode{centre}}
	papers := map[int64]*CitationGraphNode{1: centre}
	for i := 1; i <= citationGraphRings; i++ {
		node := &CitationGraphNode{Repo: &repo_model.Repository{ID: int64(i + 1)}, Ring: i}
		papers[node.Repo.ID] = node
		graph.Nodes = append(graph.Nodes, node)
		graph.Edges = append(graph.Edges, &CitationGraphEdge{From: graph.Nodes[i-1], To: node, Relation: paper_model.PaperCitationExtends})
	}
	graph.addExternal(papers, []*paper_model.ExternalCitationEdge{
		{RepoID: 1, WorkKey: "doi:10.1000/example", DOI: "10.1000/example"},
		{RepoID: 4, WorkKey: "doi:10.1000/example", DOI: "10.1000/example"},
		{RepoID: 4, WorkKey: "arxiv:2401.12345", ArXiv: "2401.12345"},
	})
	graph.layout()
	require.Len(t, graph.Nodes, 6)
	require.Len(t, graph.Edges, 6)
	assert.Len(t, graph.Rings, 4)
	assert.Equal(t, 1, graph.Nodes[4].Ring)
	assert.Equal(t, 4, graph.Nodes[5].Ring)
	assert.Equal(t, "https://doi.org/10.1000/example", graph.Nodes[4].Link)
	assert.Equal(t, "https://arxiv.org/abs/2401.12345", graph.Nodes[5].Link)
	assert.Same(t, graph.Edges[3].To, graph.Edges[4].To)
	assert.Same(t, papers[4], graph.Edges[4].From)
	assert.True(t, graph.Edges[4].CrossLink)
	assert.NotEmpty(t, graph.Edges[5].Path)
	assert.True(t, graph.HasRelation(paper_model.PaperCitationCites))
	assert.False(t, graph.HasRelation(paper_model.PaperCitationChallenges))
}

func TestCitationGraphExternalOnly(t *testing.T) {
	centre := &CitationGraphNode{Repo: &repo_model.Repository{ID: 1}}
	graph := &CitationGraph{Nodes: []*CitationGraphNode{centre}}
	var rows []*paper_model.ExternalCitationEdge
	for i := range citationExternalLimit + 1 {
		doi := fmt.Sprintf("10.1000/%d", i)
		rows = append(rows, &paper_model.ExternalCitationEdge{RepoID: 1, WorkKey: "doi:" + doi, DOI: doi})
	}
	graph.addExternal(map[int64]*CitationGraphNode{1: centre}, rows)
	graph.layout()
	assert.True(t, graph.HasExternal)
	assert.True(t, graph.ExternalTruncated)
	assert.Len(t, graph.Edges, citationExternalLimit)
	require.Len(t, graph.Nodes, citationExternalLimit+1)
	assert.False(t, cardsOverlap(graph.Nodes[1:], graph.Nodes[1].radius))
}
