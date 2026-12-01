package graphlayout

import (
	"math"
	"testing"
)

func TestContourSepNeedsOnlyTheRowsBothGroupsHave(t *testing.T) {
	o := PanelOptions()
	g := &graph{o: o, contour: map[string]map[int][2]float64{
		"a": {1: {-90, 90}, 2: {-90, 300}},
		"b": {1: {-200, 200}, 3: {-500, 500}},
	}}
	// row 1 is the only row both have; row 2 and row 3 are one group's alone
	if got, want := g.contourSep("a", "b"), 90+200+o.HGap+o.GroupGap; got != want {
		t.Errorf("contourSep = %v, want %v", got, want)
	}
	if got := g.contourSep("a", "c"); got != 0 {
		t.Errorf("a group with no neighbor's rows needs nothing, got %v", got)
	}
}

func TestCloseGapsClosesEmptyBandsToTheRoomOfTwoGroups(t *testing.T) {
	o := PanelOptions()
	room := o.HGap + 2*o.GroupGap
	g := &graph{o: o, layers: [][]string{{"a", "b"}, {"c", "d"}},
		x:    map[string]float64{"a": 0, "b": 1000, "c": 0, "d": 1000},
		byID: map[string]Node{}, groups: NewGroups(nil, []string{"a", "b", "c", "d"})}
	g.closeGaps()
	if got, want := g.x["b"]-g.x["a"], o.CardWidth+room; math.Abs(got-want) > 0.01 {
		t.Errorf("the band is closed to %v apart, want %v", got, want)
	}
	if g.x["b"] != g.x["d"] || g.x["a"] != g.x["c"] {
		t.Errorf("cards in one column moved apart: %v", g.x)
	}
	// a gap smaller than the room is left as it is
	g.x = map[string]float64{"a": 0, "b": o.CardWidth + 20, "c": 0, "d": o.CardWidth + 20}
	g.closeGaps()
	if got := g.x["b"] - g.x["a"]; got != o.CardWidth+20 {
		t.Errorf("a gap under the room moved: %v apart", got)
	}
}

// Three levels of nesting, two groups side by side that cannot both be centered under their entities: every card keeps
// its row's gap, the groups' cards stay contiguous in each row, the layout is the same twice and the root is centered
// on the cards.
func TestNestedGroupsThreeDeepStayApartAndRootCentered(t *testing.T) {
	nodes := []Node{{ID: "root"}, {ID: "a"}, {ID: "b"}}
	edges := []Edge{{"root", "a"}, {"root", "b"}}
	for _, k := range []string{"a", "b"} {
		l1, l2, l3 := k+"|1", k+"|1|2", k+"|1|2|3"
		for _, id := range []string{l1, k + "|1x", l2, k + "|1|2x", l3, k + "|1|2|3x"} {
			nodes = append(nodes, Node{ID: id})
		}
		edges = append(edges, Edge{k, l1}, Edge{k, k + "|1x"}, Edge{l1, l2}, Edge{l1, k + "|1|2x"}, Edge{l2, l3}, Edge{l2, k + "|1|2|3x"})
	}
	// the nested entity of a is wide: b's group is pushed aside rather than centered
	o := withPathOrigins(PanelOptions(), nodes)
	l := Graph(nodes, edges, o)
	if again := Graph(nodes, edges, o); len(again.Nodes) != len(l.Nodes) || again.Nodes[3] != l.Nodes[3] {
		t.Error("the layout is not the same twice")
	}
	rows := map[float64][]PositionedNode{}
	lo, hi := math.Inf(1), math.Inf(-1)
	var root PositionedNode
	for _, n := range l.Nodes {
		rows[n.Y] = append(rows[n.Y], n)
		lo, hi = math.Min(lo, n.X), math.Max(hi, n.X)
		if n.ID == "root" {
			root = n
		}
	}
	for _, row := range rows {
		for i, a := range row {
			for _, b := range row[i+1:] {
				if math.Abs(a.X-b.X) < o.CardWidth+o.HGap-0.01 {
					t.Errorf("%s and %s are %v apart in a row", a.ID, b.ID, math.Abs(a.X-b.X))
				}
			}
		}
	}
	if math.Abs(root.X-(lo+hi)/2) > 0.01 {
		t.Errorf("the root is at %v, the middle of the cards is %v", root.X, (lo+hi)/2)
	}
	for _, ol := range Outlines(l, o.Origins, o, false) {
		if n := len(Union(ol.Rects)); n != 1 {
			t.Errorf("outline %q is %d pieces", ol.Key, n)
		}
	}
}
