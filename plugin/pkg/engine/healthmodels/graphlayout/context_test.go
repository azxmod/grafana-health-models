package graphlayout

import (
	"math"
	"slices"
	"testing"
)

// shopShape is a root, a row of eight entities, one entity under the first, and the entities c, e and h each nesting a
// model of its own (the context row): the row below the model's last row is mostly empty under them. Each name in
// under gets a card of its own in the third row.
func shopShape(under ...string) ([]Node, []Edge) {
	nodes := []Node{{ID: "r"}}
	var edges []Edge
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		nodes = append(nodes, Node{ID: id})
		edges = append(edges, Edge{"r", id})
	}
	nodes = append(nodes, Node{ID: "x"})
	edges = append(edges, Edge{"a", "x"})
	for _, id := range under {
		nodes = append(nodes, Node{ID: id + "-below"})
		edges = append(edges, Edge{id, id + "-below"})
	}
	for _, id := range []string{"c", "e", "h"} {
		nodes = append(nodes, Node{ID: id + "|n"})
		edges = append(edges, Edge{id, id + "|n"})
	}
	return nodes, edges
}

func contextLayout(nodes []Node, edges []Edge) (map[string]PositionedNode, map[string]RoutedEdge) {
	o := withPathOrigins(PanelOptions(), nodes)
	o.ContextRows = true
	l := Graph(nodes, edges, o)
	at := map[string]PositionedNode{}
	for _, n := range l.Nodes {
		at[n.ID] = n
	}
	routes := map[string]RoutedEdge{}
	for _, e := range l.Edges {
		routes[e.Source+">"+e.Target] = e
	}
	return at, routes
}

func vertical(e RoutedEdge, x float64) bool {
	for _, p := range e.Points {
		if math.Abs(p[0]-x) > 1e-6 {
			return false
		}
	}
	return true
}

func TestContextCardsSitUnderTheirEntityAndLinksDropStraight(t *testing.T) {
	nodes, edges := shopShape()
	at, routes := contextLayout(nodes, edges)
	o := PanelOptions()
	for _, id := range []string{"c", "e", "h"} {
		if !near(at[id+"|n"].X, at[id].X) {
			t.Errorf("%s|n at x %v, want under %s at %v", id, at[id+"|n"].X, id, at[id].X)
		}
		if r := routes[id+">"+id+"|n"]; len(r.Points) != 2 || !vertical(r, at[id].X) {
			t.Errorf("link from %s: %v, want one straight drop", id, r.Points)
		}
	}
	limit := at["x"].X + o.CardWidth/2 + 12
	for _, r := range routes {
		if r.Target == "c|n" || r.Target == "e|n" || r.Target == "h|n" {
			for _, p := range r.Points {
				if p[0] < limit {
					t.Errorf("link %s>%s has a point at x %v, left of %v", r.Source, r.Target, p[0], limit)
				}
			}
		}
	}
}

func TestContextCardsKeepTheOrderOfTheirEntities(t *testing.T) {
	nodes, edges := shopShape()
	slices.Reverse(nodes[len(nodes)-3:])
	at, _ := contextLayout(nodes, edges)
	if !(at["c|n"].X < at["e|n"].X && at["e|n"].X < at["h|n"].X) {
		t.Errorf("context cards at %v %v %v, want the order of c, e, h", at["c|n"].X, at["e|n"].X, at["h|n"].X)
	}
}

// Two cards of one nested model are centered on their entity, and the next model's cards keep clear of them.
func TestContextCardsOfOneEntityAreCentered(t *testing.T) {
	nodes, edges := shopShape()
	nodes = append(nodes, Node{ID: "c|m"})
	edges = append(edges, Edge{"c", "c|m"})
	at, routes := contextLayout(nodes, edges)
	if mid := (at["c|n"].X + at["c|m"].X) / 2; !near(mid, at["c"].X) {
		t.Errorf("c's two cards are centered on %v, want %v", mid, at["c"].X)
	}
	if got := at["e|n"].X - math.Max(at["c|n"].X, at["c|m"].X); got < PanelOptions().CardWidth {
		t.Errorf("e's card is %v from c's last, they overlap", got)
	}
	for _, id := range []string{"c|n", "c|m"} {
		if r := routes["c>"+id]; r.Points[0][0] != at["c"].X {
			t.Errorf("link c>%s leaves at x %v, want c's center %v", id, r.Points[0][0], at["c"].X)
		}
	}
}

// Where the column under e is taken in the third row, its link jogs in the gap under its own row to the nearest free
// column, then drops straight; the others still drop straight.
func TestLinkJogsToTheNearestFreeColumn(t *testing.T) {
	nodes, edges := shopShape("e")
	at, routes := contextLayout(nodes, edges)
	o := PanelOptions()
	for _, id := range []string{"c", "h"} {
		if r := routes[id+">"+id+"|n"]; !vertical(r, at[id].X) {
			t.Errorf("link from %s: %v, want straight", id, r.Points)
		}
	}
	r := routes["e>e|n"]
	if len(r.Points) != 6 {
		t.Fatalf("link from e has %d points %v, want a jog", len(r.Points), r.Points)
	}
	ch := r.Points[2][0]
	if d := math.Abs(ch - at["e"].X); d > o.CardWidth/2+12+1e-6 {
		t.Errorf("e's link drops %v from e, want the nearest free column beside the card under it", d)
	}
	if math.Abs(ch-at["e-below"].X) < o.CardWidth/2 {
		t.Errorf("the channel at %v is inside the card under e at %v", ch, at["e-below"].X)
	}
	if !near(r.Points[1][1], r.Points[2][1]) || r.Points[1][1] > at["e-below"].Y-o.CardHeight/2 {
		t.Errorf("jog at y %v, want in the gap under e's row", r.Points[1][1])
	}
}

// A link from a model above is as before: the context row changes nothing for it.
func TestParentRowLinksAreUnchangedByContextRows(t *testing.T) {
	nodes := []Node{{ID: "~up|m|p"}, {ID: "r"}, {ID: "a"}, {ID: "b"}}
	edges := []Edge{{"r", "a"}, {"r", "b"}, {"~up|m|p", "r"}}
	o := withPathOrigins(PanelOptions(), nodes)
	want := Graph(nodes, edges, o)
	o.ContextRows = true
	got := Graph(nodes, edges, o)
	for i := range want.Edges {
		if !slices.Equal(got.Edges[i].Points, want.Edges[i].Points) {
			t.Errorf("link %d is %v, want %v", i, got.Edges[i].Points, want.Edges[i].Points)
		}
	}
}
