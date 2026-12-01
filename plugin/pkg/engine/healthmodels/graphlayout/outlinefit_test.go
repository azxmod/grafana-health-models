package graphlayout

import "testing"

func laid(o Options, cards map[string][2]float64) Layout {
	var l Layout
	for id, c := range cards {
		l.Nodes = append(l.Nodes, PositionedNode{Node: Node{ID: id}, X: c[0], Y: c[1]})
	}
	return l
}

func outlineOf(t *testing.T, list []Outline, key string) Outline {
	t.Helper()
	for _, ol := range list {
		if ol.Key == key {
			return ol
		}
	}
	t.Fatalf("no outline %q", key)
	return Outline{}
}

// Two groups whose boxes miss each other by less than plainClearance keep their row shape, so they are never nearer
// than the rows make them.
func TestPlainOutlineKeepsClearanceFromUnrelatedGroup(t *testing.T) {
	o := PanelOptions()
	cards := map[string][2]float64{
		"a1": {0, 100}, "a2": {300, 236},
		// b1's outline starts 4 units right of a's box (a ends at 300+90+16)
		"b1": {410 + outlinePad + o.CardWidth/2, 100},
	}
	origins := []Origin{{ID: "a1", Kind: KindNested, Parent: "a"}, {ID: "a2", Kind: KindNested, Parent: "a"}, {ID: "b1", Kind: KindNested, Parent: "b"}}
	list := Outlines(laid(o, cards), origins, o, false)
	if n := len(outlineOf(t, list, "a").Rects); n < 2 {
		t.Errorf("the outline of a is one box %d rect(s) wide, want its rows", n)
	}
}

// A nested group's plain box that would reach out of the outline of the group it is in stays as rows.
func TestPlainOutlineStaysInsideItsParent(t *testing.T) {
	o := PanelOptions()
	cards := map[string][2]float64{"m1": {0, 100}, "c1": {0, 236}, "c2": {300, 372}}
	origins := []Origin{
		{ID: "m1", Kind: KindNested, Parent: "o"},
		{ID: "c1", Kind: KindNested, Parent: "m1"},
		{ID: "c2", Kind: KindNested, Parent: "m1"},
	}
	list := Outlines(laid(o, cards), origins, o, false)
	parent, child := outlineOf(t, list, "o"), outlineOf(t, list, "m1")
	for _, r := range child.Rects {
		if !coveredBy(parent.Rects, grown(r, 1)) {
			t.Errorf("the outline of m1 (%v) reaches out of the outline of o (%v)", r, parent.Rects)
		}
	}
}

func TestCoveredBy(t *testing.T) {
	rects := []Rect{{0, 0, 10, 10}, {10, 0, 10, 5}}
	if !coveredBy(rects, Rect{2, 2, 15, 3}) {
		t.Error("a strip over both rectangles is covered")
	}
	if coveredBy(rects, Rect{2, 2, 15, 8}) {
		t.Error("a rectangle reaching into the empty corner is not covered")
	}
}
