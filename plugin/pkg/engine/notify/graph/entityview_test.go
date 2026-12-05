package graph

import (
	"fmt"
	"slices"
	"testing"
)

func ids(nodes []GraphNode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.ID
	}
	slices.Sort(out)
	return out
}

func has(edges []GraphEdge, s, t string) bool {
	return slices.Contains(edges, GraphEdge{Source: s, Target: t})
}

// shopView: root > checkout (commitment) > orders > storage > disk (failing), storage > fan and orders > queue (healthy
// siblings), root > search (commitment); a model above nests the root and another entity nests storage.
func shopView() ([]GraphNode, []GraphEdge) {
	nodes := []GraphNode{
		{ID: "root", Kind: KindOwn, State: "Unhealthy"},
		{ID: "checkout", Kind: KindOwn, State: "Unhealthy", Commitment: true},
		{ID: "search", Kind: KindOwn, State: "Healthy", Commitment: true},
		{ID: "orders", Kind: KindOwn, State: "Unhealthy"},
		{ID: "storage", Kind: KindOwn, State: "Unhealthy"},
		{ID: "disk", Kind: KindOwn, State: "Unhealthy"},
		{ID: "fan", Kind: KindOwn, State: "Healthy"},
		{ID: "queue", Kind: KindOwn, State: "Healthy"},
		{ID: "~up|m/a|top", Kind: KindParent, ParentKey: "~up|m/a", State: "Unhealthy", Commitment: true},
		{ID: "~up|m/b|use", Kind: KindParent, ParentKey: "~up|m/b", State: "Unhealthy"},
	}
	edges := []GraphEdge{{"root", "checkout"}, {"root", "search"}, {"checkout", "orders"}, {"orders", "storage"}, {"orders", "queue"},
		{"storage", "disk"}, {"storage", "fan"}, {"~up|m/a|top", "root"}, {"~up|m/b|use", "storage"}}
	return nodes, edges
}

func TestEntityViewKeepsTheChainAndTheFailingPath(t *testing.T) {
	nodes, edges := shopView()
	got, ge, cut := EntityView(nodes, edges, "storage")
	want := []string{"checkout", "disk", "orders", "root", "storage", "~up|m/a|top", "~up|m/b|use"}
	if !cut || !slices.Equal(ids(got), want) {
		t.Fatalf("kept %v, want %v", ids(got), want)
	}
	if !has(ge, "orders", "storage") || !has(ge, "storage", "disk") || !has(ge, "~up|m/a|top", "root") || !has(ge, "~up|m/b|use", "storage") || len(ge) != 6 {
		t.Errorf("edges %v", ge)
	}
}

// A commitment and an unknown entity keep the graph.
func TestEntityViewLeavesACommitmentAlone(t *testing.T) {
	nodes, edges := shopView()
	for _, id := range []string{"checkout", "nope"} {
		got, _, cut := EntityView(nodes, edges, id)
		if cut || len(got) != len(nodes) {
			t.Errorf("%s: cut %v, %d cards", id, cut, len(got))
		}
	}
}

// An entity failing on its own signal has nothing below it.
func TestEntityViewWithoutAFailingEnd(t *testing.T) {
	nodes, edges := shopView()
	nodes[5].State = "Healthy"
	got, _, _ := EntityView(nodes, edges, "storage")
	if slices.Contains(ids(got), "disk") || slices.Contains(ids(got), "fan") {
		t.Errorf("kept %v", ids(got))
	}
}

func TestEntityViewCapsTheFailingEnds(t *testing.T) {
	nodes := []GraphNode{{ID: "r", Kind: KindOwn, State: "Unhealthy"}, {ID: "e", Kind: KindOwn, State: "Unhealthy"}}
	edges := []GraphEdge{{"r", "e"}}
	for i := 0; i < 7; i++ {
		id := fmt.Sprintf("c%d", i)
		nodes = append(nodes, GraphNode{ID: id, Kind: KindOwn, State: "Degraded"})
		edges = append(edges, GraphEdge{"e", id})
	}
	got, _, _ := EntityView(nodes, edges, "e")
	if len(got) != 2+MaxFailingEnds {
		t.Errorf("%d cards, want %d", len(got), 2+MaxFailingEnds)
	}
}

// Many dependents fold: the commitments stay, then the worst states, the rest is one card with the worst state.
func TestEntityViewFoldsTheModelsAbove(t *testing.T) {
	nodes := []GraphNode{{ID: "root", Kind: KindOwn}, {ID: "e", Kind: KindOwn, State: "Unhealthy"}}
	edges := []GraphEdge{{"root", "e"}}
	for i := 0; i < 12; i++ {
		n := GraphNode{ID: fmt.Sprintf("~up|m/%d|x", i), Title: fmt.Sprintf("D%02d", i), Kind: KindParent, ParentKey: fmt.Sprintf("~up|m/%d", i), State: "Healthy", Commitment: i == 9}
		if i == 11 {
			n.State = "Unhealthy"
		}
		nodes = append(nodes, n)
		edges = append(edges, GraphEdge{n.ID, "e"})
	}
	got, ge, _ := EntityView(nodes, edges, "e")
	var above []GraphNode
	for _, n := range got {
		if n.Kind == KindParent {
			above = append(above, n)
		}
	}
	if len(above) != MaxRowCards {
		t.Fatalf("%d cards above, want %d: %v", len(above), MaxRowCards, ids(above))
	}
	if !slices.Contains(ids(above), "~up|m/9|x") || !slices.Contains(ids(above), "~up|m/11|x") {
		t.Errorf("the commitment and the unhealthy one stay: %v", ids(above))
	}
	var more GraphNode
	for _, n := range above {
		if n.ID == foldedParentKey {
			more = n
		}
	}
	if more.Title != "and 8 more" || !more.Folded || !has(ge, foldedParentKey, "e") {
		t.Errorf("folded card %+v, edges %v", more, ge)
	}
}

// The chain of ancestors is cut at MaxAncestorRows rows; what nests a cut entity hangs from the highest row kept.
func TestEntityViewCapsTheRowsAbove(t *testing.T) {
	var nodes []GraphNode
	var edges []GraphEdge
	for i := 0; i < 7; i++ {
		nodes = append(nodes, GraphNode{ID: fmt.Sprintf("a%d", i), Kind: KindOwn, State: "Unhealthy"})
		if i > 0 {
			edges = append(edges, GraphEdge{fmt.Sprintf("a%d", i-1), fmt.Sprintf("a%d", i)})
		}
	}
	nodes = append(nodes, GraphNode{ID: "~up|m/x|n", Kind: KindParent, ParentKey: "~up|m/x", State: "Unhealthy"})
	edges = append(edges, GraphEdge{"~up|m/x|n", "a0"})
	got, ge, _ := EntityView(nodes, edges, "a6")
	if want := []string{"a3", "a4", "a5", "a6", "~up|m/x|n"}; !slices.Equal(ids(got), want) {
		t.Fatalf("kept %v, want %v", ids(got), want)
	}
	if !has(ge, "~up|m/x|n", "a3") {
		t.Errorf("edges %v", ge)
	}
}

// The model's root keeps the whole graph, as a commitment does.
func TestEntityViewLeavesTheRootAlone(t *testing.T) {
	nodes, edges := shopView()
	got, ge, cut := EntityView(nodes, edges, "root")
	if cut || len(got) != len(nodes) || len(ge) != len(edges) {
		t.Errorf("root: cut %v, %d cards, %d edges", cut, len(got), len(ge))
	}
}

// A row of ancestors of more than MaxRowCards folds too: the commitments and the failing ones stay, the folded card is of
// the model itself and links to the entity.
func TestEntityViewFoldsARowOfAncestors(t *testing.T) {
	nodes := []GraphNode{{ID: "root", Kind: KindOwn, State: "Unhealthy"}, {ID: "e", Kind: KindOwn, State: "Unhealthy"}}
	edges := []GraphEdge{}
	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("a%d", i)
		nodes = append(nodes, GraphNode{ID: id, Title: id, Kind: KindOwn, State: "Healthy", Commitment: i == 7})
		edges = append(edges, GraphEdge{"root", id}, GraphEdge{id, "e"})
	}
	nodes[2+3].State = "Unhealthy" // a3 is failing
	got, ge, _ := EntityView(nodes, edges, "e")
	var folded GraphNode
	own := 0
	for _, n := range got {
		if n.Folded {
			folded = n
		} else if n.ID[0] == 'a' {
			own++
		}
	}
	if own != MaxRowCards-1 || folded.Title != "and 4 more" || folded.Kind != KindOwn || !has(ge, "root", folded.ID) || !has(ge, folded.ID, "e") {
		t.Errorf("%d ancestors, folded %+v, edges %v", own, folded, ge)
	}
	if !slices.Contains(ids(got), "a7") || !slices.Contains(ids(got), "a3") {
		t.Errorf("the commitment and the failing one stay: %v", ids(got))
	}
}

// A folded card says how many are failing among the folded ones.
func TestFoldedCardCountsTheFailing(t *testing.T) {
	nodes := []GraphNode{{ID: "root", Kind: KindOwn}, {ID: "e", Kind: KindOwn, State: "Unhealthy"}}
	edges := []GraphEdge{{"root", "e"}}
	for i := 0; i < 9; i++ {
		n := GraphNode{ID: fmt.Sprintf("~up|m/%d|x", i), Title: fmt.Sprintf("D%d", i), Kind: KindParent, ParentKey: fmt.Sprintf("~up|m/%d", i), State: "Healthy", Commitment: i < 4}
		if i == 6 {
			n.State = "Unhealthy"
		}
		if i == 7 {
			n.State = "Degraded"
		}
		nodes = append(nodes, n)
		edges = append(edges, GraphEdge{n.ID, "e"})
	}
	got, _, _ := EntityView(nodes, edges, "e")
	found := false
	for _, n := range got {
		if n.Folded {
			found = true
			if n.Title != "and 5 more, 1 unhealthy, 1 degraded" {
				t.Errorf("folded title %q", n.Title)
			}
		}
	}
	if !found {
		t.Error("no folded card")
	}
}
