package graph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// FailingPath is what an expanded graph (ReadFailing) says about the entity the card is for.
type FailingPath struct {
	// Expanded is whether the graph has entities of nested models: the card's image is drawn expanded
	Expanded bool
	// Cause is the card's text line: the deepest failing entity the card's entity depends on, through relationships
	// and nesting, and the way to it, with several how many more ("Cause: Baskets, via Checkout requests › Gateway ›
	// Orders › Basket backend"); when the entity's own signal fails with nothing failing below it, the signal ("Cause:
	// Error rate signal"); "" when nothing fails
	Cause string
	// Path is the failing ends below the entity and the states of everything below it (the thread's lines)
	Path card.Path
}

// Failing reads the expanded graph below focus ("": the root of the graph, the entity nothing points to): the cause
// is the worst failing entity that has no failing entity below it (a leaf of the failing path; Unhealthy before
// Degraded, then the deepest, then the first), with its own description when it has one. A graph with a cycle is
// read once per entity.
func Failing(nodes []GraphNode, edges []GraphEdge, focus string) FailingPath {
	byID := map[string]GraphNode{}
	var out FailingPath
	for _, n := range nodes {
		byID[n.ID] = n
		if n.ModelID != "" {
			out.Expanded = true
		}
	}
	children := map[string][]string{}
	for _, e := range edges {
		children[e.Source] = append(children[e.Source], e.Target)
	}
	if focus == "" {
		focus = rootOfGraph(nodes, edges)
	}
	if _, ok := byID[focus]; !ok {
		return out
	}
	parent := map[string]string{}
	depth := map[string]int{focus: 0}
	order := []string{focus}
	for i := 0; i < len(order); i++ {
		for _, c := range children[order[i]] {
			if _, seen := depth[c]; !seen {
				depth[c], parent[c] = depth[order[i]]+1, order[i]
				order = append(order, c)
			}
		}
	}
	failing := func(id string) bool { s := byID[id].State; return s == "Degraded" || s == "Unhealthy" }
	out.Path = card.Path{Ends: map[string]card.End{}, Seen: map[string]card.End{}}
	var leaves []string
	for _, id := range order {
		if id != focus {
			out.Path.Seen[id] = card.End{Title: cmp.Or(byID[id].Title, id), State: byID[id].State}
		}
		if !failing(id) {
			continue
		}
		if !slices.ContainsFunc(children[id], func(c string) bool { _, below := depth[c]; return below && failing(c) }) {
			leaves = append(leaves, id)
			if id != focus {
				out.Path.Ends[id] = out.Path.Seen[id]
			}
		}
	}
	if len(leaves) == 0 {
		return out
	}
	rank := func(id string) int { return map[string]int{"Unhealthy": 2, "Degraded": 1}[byID[id].State] }
	slices.SortStableFunc(leaves, func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(b), rank(a)), cmp.Compare(depth[b], depth[a]))
	})
	leaf := byID[leaves[0]]
	if leaf.ID == focus {
		out.Cause = ownSignals(leaf)
		return out
	}
	// The way down names an entity once: a nesting entity and the nested root share a name, and the card's own
	// entity and the cause are named already
	known := map[string]bool{cmp.Or(byID[focus].Title, focus): true, cmp.Or(leaf.Title, leaf.ID): true}
	var via []string
	for id := parent[leaf.ID]; id != "" && id != focus; id = parent[id] {
		if title := cmp.Or(byID[id].Title, id); !known[title] {
			via = append([]string{title}, via...)
			known[title] = true
		}
	}
	text := "Cause: " + cmp.Or(leaf.Title, leaf.ID)
	if len(via) > 0 {
		text += ", via " + strings.Join(via, " › ")
	}
	if leaf.Description != "" {
		text += ": " + leaf.Description
	}
	if n := len(leaves) - 1; n > 0 {
		text += fmt.Sprintf(", and %d more", n)
	}
	out.Cause = text
	return out
}

// ownSignals is the cause when the entity itself fails with nothing failing below it: its worst failing signal
// ("Cause: Error rate signal", with several ", and 1 more"); "" when it names none.
func ownSignals(n GraphNode) string {
	lines := strings.Split(strings.TrimSpace(n.Issues), "\n")
	name, _, _ := strings.Cut(lines[0], ": ")
	if name == "" {
		return ""
	}
	text := "Cause: " + name + " signal"
	if more := len(lines) - 1; more > 0 {
		text += fmt.Sprintf(", and %d more", more)
	}
	return text
}

// TestEntity is the entity a test card is about: the model's first commitment, else its root; false for an empty graph.
func TestEntity(nodes []GraphNode, edges []GraphEdge) (GraphNode, bool) {
	for _, n := range nodes {
		if n.Commitment {
			return n, true
		}
	}
	root := rootOfGraph(nodes, edges)
	for _, n := range nodes {
		if root != "" && n.ID == root {
			return n, true
		}
	}
	return GraphNode{}, false
}

// rootOfGraph is the entity nothing points to with the most below it; "" for an empty graph.
func rootOfGraph(nodes []GraphNode, edges []GraphEdge) string {
	child := map[string]bool{}
	for _, e := range edges {
		child[e.Target] = true
	}
	for _, n := range nodes {
		if !child[n.ID] {
			return n.ID
		}
	}
	return ""
}
