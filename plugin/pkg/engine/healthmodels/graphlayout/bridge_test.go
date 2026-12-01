package graphlayout

import "testing"

// Rows of an outline that overlap in x by less than a bridge (a sliver the union would split at the 0.5 snap), or not at
// all, stay one piece holding every card.
func TestRowsThatMeetNarrowlyStayOnePiece(t *testing.T) {
	o := PanelOptions()
	for _, shift := range []float64{o.CardWidth + 2*outlinePad - 0.3, o.CardWidth + 2*outlinePad, o.CardWidth + 400} {
		l := laid(o, map[string][2]float64{"a": {0, 100}, "b": {shift, 100 + o.CardHeight + o.VGap}})
		origins := []Origin{{ID: "a", Kind: KindNested, Parent: "k"}, {ID: "b", Kind: KindNested, Parent: "k"}}
		ol := outlineOf(t, Outlines(l, origins, o, false), "k")
		if n := len(Union(ol.Rects)); n != 1 {
			t.Errorf("shift %v: the outline is %d pieces", shift, n)
		}
		for _, n := range l.Nodes {
			if !inPolygon(ol.Polygon, Point{n.X, n.Y}) {
				t.Errorf("shift %v: card %s is outside the outline", shift, n.ID)
			}
		}
	}
}

// Rows whose bands overlap vertically (a nested outline's pad is wider than half the gap) and that do not meet in x are
// bridged in the overlap.
func TestRowsWithOverlappingBandsAreBridged(t *testing.T) {
	o := ImageOptions()
	l := laid(o, map[string][2]float64{"a": {0, 100}, "b": {600, 100 + o.CardHeight + 10}})
	origins := []Origin{{ID: "a", Kind: KindNested, Parent: "k"}, {ID: "b", Kind: KindNested, Parent: "k"}}
	ol := outlineOf(t, Outlines(l, origins, o, false), "k")
	if n := len(Union(ol.Rects)); n != 1 {
		t.Errorf("the outline is %d pieces", n)
	}
}
