package graphlayout

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var small = Options{CardWidth: 100, CardHeight: 40, HGap: 20, VGap: 60}

func nodesOf(ids ...string) []Node {
	out := make([]Node, len(ids))
	for i, id := range ids {
		out[i] = Node{ID: id, Title: id, State: "Healthy"}
	}
	return out
}

func edgesOf(pairs ...string) []Edge {
	var out []Edge
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Edge{Source: pairs[i], Target: pairs[i+1]})
	}
	return out
}

func pos(l Layout, id string) PositionedNode {
	for _, n := range l.Nodes {
		if n.ID == id {
			return n
		}
	}
	panic("no node " + id)
}

func route(l Layout, source, target string) RoutedEdge {
	for _, e := range l.Edges {
		if e.Source == source && e.Target == target {
			return e
		}
	}
	panic("no edge " + source + "->" + target)
}

func TestDepthIsTheShortestPathFromARoot(t *testing.T) {
	l := Graph(nodesOf("root", "a", "b", "shared"), edgesOf("root", "a", "a", "b", "root", "shared", "b", "shared"), small)
	got := map[string]int{}
	for _, n := range l.Nodes {
		got[n.ID] = n.Depth
	}
	for id, want := range map[string]int{"root": 0, "a": 1, "b": 2, "shared": 1} {
		if got[id] != want {
			t.Errorf("%s on row %d, want %d", id, got[id], want)
		}
	}
}

func TestSingleRootIsInTheMiddleAndTheBoundsFitTheCards(t *testing.T) {
	l := Graph(nodesOf("root", "a", "b", "a1", "a2", "a3", "a4"),
		edgesOf("root", "a", "root", "b", "a", "a1", "a", "a2", "a", "a3", "a", "a4"), small)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, n := range l.Nodes {
		lo, hi = math.Min(lo, n.X-50), math.Max(hi, n.X+50)
	}
	if !near(lo, 0) || !near(hi, l.Width) {
		t.Errorf("cards span %v to %v, the layout is %v wide", lo, hi, l.Width)
	}
	if r := pos(l, "root"); !near(r.X, l.Width/2) {
		t.Errorf("root at %v, the middle is %v", r.X, l.Width/2)
	}
}

func TestEmptyAndOddGraphs(t *testing.T) {
	if l := Graph(nil, edgesOf("a", "b"), small); len(l.Nodes) != 0 || l.Width != 0 {
		t.Errorf("no nodes gave %+v", l)
	}
	// a cycle, an edge to an unknown node, a self link and a duplicate: placed, not routed
	l := Graph(nodesOf("a", "b"), edgesOf("a", "b", "b", "a", "a", "x", "a", "a", "a", "b"), small)
	if len(l.Nodes) != 2 || len(l.Edges) != 2 {
		t.Errorf("%d nodes, %d edges", len(l.Nodes), len(l.Edges))
	}
}

func TestRowsAreOrderedByTheirParents(t *testing.T) {
	l := Graph(nodesOf("root", "left", "right", "z-under-left", "a-under-right"),
		edgesOf("root", "left", "root", "right", "left", "z-under-left", "right", "a-under-right"), small)
	if pos(l, "left").X >= pos(l, "right").X || pos(l, "z-under-left").X >= pos(l, "a-under-right").X {
		t.Errorf("the children do not follow their parents: %+v", l.Nodes)
	}
}

func TestLinkBetweenNeighborsGoesStraightAcross(t *testing.T) {
	l := Graph(nodesOf("root", "a", "b"), edgesOf("root", "a", "root", "b", "a", "b"), small)
	e := route(l, "a", "b")
	if !e.Peer || len(e.Points) != 2 || e.Points[0][1] != e.Points[1][1] {
		t.Errorf("link a->b %v peer %v", e.Points, e.Peer)
	}
}

func TestEveryLinkIsOrthogonalAndBehindNoCard(t *testing.T) {
	for name, g := range map[string]struct {
		nodes []Node
		edges []Edge
	}{
		"far on a row": {nodesOf("r", "a", "b", "c", "d"), edgesOf("r", "a", "r", "b", "r", "c", "r", "d", "a", "d")},
		"upwards":      {nodesOf("r", "a", "b", "c"), edgesOf("r", "a", "r", "b", "a", "c", "c", "b")},
	} {
		t.Run(name, func(t *testing.T) {
			l := Graph(g.nodes, g.edges, small)
			for _, e := range l.Edges {
				for i := 0; i+1 < len(e.Points); i++ {
					p, q := e.Points[i], e.Points[i+1]
					if p[0] != q[0] && p[1] != q[1] {
						t.Errorf("%s->%s has a slanted segment %v-%v", e.Source, e.Target, p, q)
					}
					for _, n := range l.Nodes {
						if n.ID == e.Source || n.ID == e.Target {
							continue
						}
						if segmentHitsCard(p, q, n, small) {
							t.Errorf("%s->%s runs behind %s", e.Source, e.Target, n.ID)
						}
					}
				}
			}
		})
	}
}

func segmentHitsCard(p, q Point, n PositionedNode, o Options) bool {
	x0, x1 := math.Min(p[0], q[0]), math.Max(p[0], q[0])
	y0, y1 := math.Min(p[1], q[1]), math.Max(p[1], q[1])
	return x1 > n.X-o.CardWidth/2 && x0 < n.X+o.CardWidth/2 && y1 > n.Y-o.CardHeight/2 && y0 < n.Y+o.CardHeight/2
}

func TestParentsWithTheSameChildrenShareAJunction(t *testing.T) {
	l := Graph(nodesOf("r", "a", "b", "c", "d"), edgesOf("r", "a", "r", "b", "a", "c", "a", "d", "b", "c", "b", "d"), small)
	last := func(e RoutedEdge) Point { return e.Points[len(e.Points)-1] }
	if last(route(l, "a", "c")) != last(route(l, "b", "c")) {
		t.Errorf("a and b lead to the same children and enter c apart: %v, %v", route(l, "a", "c").Points, route(l, "b", "c").Points)
	}
}

// bend is the height of a link's horizontal run below its source (NaN: a straight vertical link, which has none).
func bend(e RoutedEdge) float64 {
	for i := 0; i+1 < len(e.Points); i++ {
		if e.Points[i][1] == e.Points[i+1][1] && e.Points[i][0] != e.Points[i+1][0] {
			return e.Points[i][1]
		}
	}
	return math.NaN()
}

// All the links of a parent bend at one height, whatever the state of their targets.
func TestOneBendHeightPerParent(t *testing.T) {
	for _, states := range [][]string{{"Healthy", "Healthy", "Healthy"}, {"Unhealthy", "Unknown", "Healthy"}, {"Degraded", "Healthy", "Unhealthy"}} {
		nodes := nodesOf("root", "a", "b", "c")
		for i, s := range states {
			nodes[i+1].State = s
		}
		l := Graph(nodes, edgesOf("root", "a", "root", "b", "root", "c"), small)
		var heights []float64
		for _, e := range l.Edges {
			if h := bend(e); !math.IsNaN(h) {
				heights = append(heights, h)
			}
		}
		if len(heights) == 0 {
			t.Fatalf("%v: no link bends", states)
		}
		for _, h := range heights {
			if h != heights[0] {
				t.Errorf("%v: bend heights %v", states, heights)
				break
			}
		}
	}
}

// Every parent of the fixtures: its links to the row below turn at one height, or run straight down.
func TestFixturesBendOncePerParent(t *testing.T) {
	for name, fx := range loadFixtures(t) {
		l := Graph(fx.nodeList(), fx.edgeList(), withPathOrigins(PanelOptions(), fx.nodeList()))
		byID := map[string]PositionedNode{}
		for _, n := range l.Nodes {
			byID[n.ID] = n
		}
		heights := map[string][]float64{}
		for _, e := range l.Edges {
			if byID[e.Target].Depth != byID[e.Source].Depth+1 {
				continue
			}
			if h := bend(e); !math.IsNaN(h) {
				heights[e.Source] = append(heights[e.Source], h)
			}
		}
		for source, hs := range heights {
			if slices.Max(hs) != slices.Min(hs) {
				t.Errorf("%s: %s bends at %v", name, source, hs)
			}
		}
	}
}

func TestOnlyChildSitsUnderItsParent(t *testing.T) {
	// Orders has one child, Queue; Cache has two parents, Catalog and Other
	l := Graph(nodesOf("root", "orders", "catalog", "other", "queue", "cache"),
		edgesOf("root", "orders", "root", "catalog", "root", "other", "orders", "queue", "catalog", "cache", "other", "cache"), small)
	if pos(l, "queue").X != pos(l, "orders").X {
		t.Errorf("queue at %v, its parent at %v", pos(l, "queue").X, pos(l, "orders").X)
	}
	if e := route(l, "orders", "queue"); len(e.Points) != 2 {
		t.Errorf("link orders->queue is not one straight line: %v", e.Points)
	}
	// a child with two parents is not moved under one of them
	if pos(l, "cache").X == pos(l, "catalog").X {
		t.Errorf("cache has two parents and sits under one")
	}
}

func TestOnlyChildKeepsTheNearestFreeSpotNextToACard(t *testing.T) {
	// Two parents side by side, each with one child, and a third child of the root's other branch squeezed between
	l := Graph(nodesOf("root", "a", "b", "a1", "b1"), edgesOf("root", "a", "root", "b", "a", "a1", "b", "b1"), small)
	sep := small.CardWidth + small.HGap
	if pos(l, "b1").X-pos(l, "a1").X < sep-1e-9 {
		t.Errorf("a1 and b1 overlap: %v and %v", pos(l, "a1").X, pos(l, "b1").X)
	}
	l = Graph(nodesOf("root", "a", "b", "a1", "b1", "b2"), edgesOf("root", "a", "root", "b", "a", "a1", "b", "b1", "b", "b2"), small)
	if pos(l, "a1").X != pos(l, "a").X {
		t.Errorf("a1 at %v, a at %v", pos(l, "a1").X, pos(l, "a").X)
	}
	row := []float64{}
	for _, n := range l.Nodes {
		if n.Depth == 2 {
			row = append(row, n.X)
		}
	}
	slices.Sort(row)
	for i := 1; i < len(row); i++ {
		if row[i]-row[i-1] < sep-1e-9 {
			t.Errorf("cards of the row overlap: %v", row)
		}
	}
}

func TestLinesJumpOverCrossings(t *testing.T) {
	cross := []RoutedEdge{
		{Points: []Point{{0, 10}, {100, 10}}},
		{Points: []Point{{50, 0}, {50, 20}}},
	}
	if got := Crossings(cross, 0); len(got[0]) != 1 || got[0][0] != 50 {
		t.Errorf("crossings of the horizontal link: %v", got)
	}
	if got := Crossings(cross, 1); len(got) != 0 {
		t.Errorf("the vertical link hops: %v", got)
	}
	if p := LinkPath(cross, 0); p != "M0,10 L44,10 A6,6 0 0 1 56,10 L100,10" {
		t.Errorf("path %s", p)
	}
	// meeting at an end is a junction, not a crossing
	meet := []RoutedEdge{{Points: []Point{{0, 10}, {100, 10}}}, {Points: []Point{{50, 10}, {50, 20}}}}
	if got := Crossings(meet, 0); len(got) != 0 {
		t.Errorf("a junction hops: %v", got)
	}
	// a crossing closer than an arc to the end is left plain
	near := []RoutedEdge{{Points: []Point{{0, 10}, {100, 10}}}, {Points: []Point{{3, 0}, {3, 20}}}}
	if got := Crossings(near, 0); len(got) != 0 {
		t.Errorf("a crossing near the end hops: %v", got)
	}
}

func (f fixture) nodeList() []Node {
	var out []Node
	for _, n := range f.Nodes {
		out = append(out, Node{ID: n[0], Title: n[1], State: n[2]})
	}
	return out
}

func (f fixture) edgeList() []Edge {
	var out []Edge
	for _, e := range f.Edges {
		out = append(out, Edge{Source: e[0], Target: e[1]})
	}
	return out
}

func loadFixtures(t *testing.T) map[string]fixture {
	t.Helper()
	files, _ := filepath.Glob("testdata/*.json")
	out := map[string]fixture{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var fx fixture
		if err := json.Unmarshal(raw, &fx); err != nil {
			t.Fatal(err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".json")] = fx
	}
	return out
}

// The test models stay readable: few crossings, no link around the edge of the cards.
func TestFixturesStayReadable(t *testing.T) {
	limits := map[string]int{"onlineShop": 3, "hmShop": 4, "gateway": 0, "commitmentsExpanded": 0}
	for name, fx := range loadFixtures(t) {
		limit, ok := limits[name]
		if !ok {
			continue
		}
		l := Graph(fx.nodeList(), fx.edgeList(), withPathOrigins(PanelOptions(), fx.nodeList()))
		crossings := 0
		for i := range l.Edges {
			for _, xs := range Crossings(l.Edges, i) {
				crossings += len(xs)
			}
		}
		if crossings > limit {
			t.Errorf("%s: %d crossings, at most %d", name, crossings, limit)
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, n := range l.Nodes {
			lo, hi = math.Min(lo, n.X-PanelOptions().CardWidth/2), math.Max(hi, n.X+PanelOptions().CardWidth/2)
		}
		for _, e := range l.Edges {
			for _, p := range e.Points {
				if p[0] < lo-1e-9 || p[0] > hi+1e-9 {
					t.Errorf("%s: link %s->%s goes around the edge", name, e.Source, e.Target)
				}
			}
		}
	}
}
