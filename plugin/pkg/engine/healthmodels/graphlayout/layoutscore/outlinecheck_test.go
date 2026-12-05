package layoutscore

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// shape builds a laid out drawing by hand: e1 and e2 are the model's own cards, n1 a card of the group e1 (its cards
// have the parent e1), n2 a card of the group n1.
func shape(cards map[string][2]float64, outlines ...graphlayout.Outline) Laid {
	f := Fixture{View: ViewDash, Nodes: []FixtureNode{
		{ID: "e1", Kind: "own"}, {ID: "e2", Kind: "own"},
		{ID: "n1", Kind: "nested", ParentKey: "e1"}, {ID: "n2", Kind: "nested", ParentKey: "n1"},
		{ID: "x", Kind: "own"},
	}}
	l := Laid{Profile: Profile{Fixture: f, Options: graphlayout.PanelOptions()}, Outlines: outlines}
	for _, id := range []string{"e1", "e2", "n1", "n2", "x"} {
		if at, ok := cards[id]; ok {
			l.Layout.Nodes = append(l.Layout.Nodes, graphlayout.PositionedNode{Node: graphlayout.Node{ID: id}, X: at[0], Y: at[1]})
		}
	}
	return l
}

func orect(x0, y0, x1, y1 float64) graphlayout.Rect {
	return graphlayout.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

func around(l Laid, id string, pad float64) graphlayout.Rect {
	for _, n := range l.Layout.Nodes {
		if n.ID == id {
			r := cardRect(n, l.Profile.Options).grow(pad)
			return orect(r.x0, r.y0, r.x1, r.y1)
		}
	}
	panic(id)
}

// nestedPair is a clean drawing: group e1 holds n1 and, inside it, the group n1 holds n2.
func nestedPair() Laid {
	l := shape(map[string][2]float64{"e1": {0, 0}, "n1": {0, 200}, "n2": {0, 360}})
	outer := around(l, "n1", 24)
	low := around(l, "n2", 24)
	outer = orect(outer.X, outer.Y, outer.X+outer.Width, low.Y+low.Height)
	l.Outlines = []graphlayout.Outline{
		{Key: "e1", Rects: []graphlayout.Rect{outer}, Members: []string{"n1", "n2"}},
		{Key: "n1", Rects: []graphlayout.Rect{around(l, "n2", 12)}, Members: []string{"n2"}},
	}
	return l
}

func scoreOf(l Laid) Score {
	var s Score
	outlines(&s, l)
	return s
}

func TestOutlinesCleanScoresZero(t *testing.T) {
	if s := scoreOf(nestedPair()); s.OutlineBroken+s.SiblingOverlap+s.NotNested+s.CardsOffGroup != 0 {
		t.Errorf("clean drawing: %+v %v", s, s.Problems)
	}
}

func TestOutlineInFragments(t *testing.T) {
	l := nestedPair()
	l.Outlines[0].Rects = []graphlayout.Rect{around(l, "n1", 24), around(l, "n2", 24)} // two pieces with a gap between
	if s := scoreOf(l); s.OutlineBroken != 1 {
		t.Errorf("fragments: broken %d, want 1 (%v)", s.OutlineBroken, s.Problems)
	}
	// two rectangles that meet at a corner only are two pieces and a pinched corner
	l.Outlines[0].Rects = []graphlayout.Rect{orect(0, 0, 100, 100), orect(100, 100, 200, 200)}
	if n := brokenness(rectsOf(l.Outlines[0])); n != 2 {
		t.Errorf("corner touch: %d, want 2", n)
	}
	// a ring of four rectangles has a hole
	ring := []rect{{0, 0, 300, 100}, {0, 200, 300, 300}, {0, 100, 100, 200}, {200, 100, 300, 200}}
	if n := brokenness(ring); n != 1 {
		t.Errorf("ring: %d, want 1", n)
	}
	// an L of two rectangles that share an edge is fine
	if n := brokenness([]rect{{0, 0, 200, 50}, {0, 50, 50, 200}}); n != 0 {
		t.Errorf("L shape: %d, want 0", n)
	}
}

func rectsOf(o graphlayout.Outline) []rect {
	var rs []rect
	for _, q := range o.Rects {
		rs = append(rs, fromOutline(q))
	}
	return rs
}

func TestSteppedSiblingsOverlap(t *testing.T) {
	// two L-shaped outlines of unrelated groups overlap in a corner; neither one's bounding box holds the other's center
	l := shape(nil,
		graphlayout.Outline{Key: "e1", Rects: []graphlayout.Rect{orect(0, 0, 200, 50), orect(0, 50, 50, 200)}},
		graphlayout.Outline{Key: "e2", Rects: []graphlayout.Rect{orect(150, 40, 350, 90), orect(300, 90, 350, 300)}},
	)
	if s := scoreOf(l); s.SiblingOverlap != 1 || s.OutlineBroken != 0 {
		t.Errorf("overlap: %+v %v", s, s.Problems)
	}
	// 2 units apart is too near; 10 apart is clear
	for gap, want := range map[float64]int{2: 1, 10: 0} {
		l := shape(nil,
			graphlayout.Outline{Key: "e1", Rects: []graphlayout.Rect{orect(0, 0, 100, 100)}},
			graphlayout.Outline{Key: "e2", Rects: []graphlayout.Rect{orect(100+gap, 0, 200+gap, 100)}},
		)
		if s := scoreOf(l); s.SiblingOverlap != want {
			t.Errorf("gap %v: %d, want %d", gap, s.SiblingOverlap, want)
		}
	}
}

func TestChildPokesOutOfParent(t *testing.T) {
	l := nestedPair()
	r := l.Outlines[1].Rects[0]
	r.Width += 200 // out of the right side of e1's outline
	l.Outlines[1].Rects = []graphlayout.Rect{r}
	if s := scoreOf(l); s.NotNested != 1 || s.SiblingOverlap != 0 {
		t.Errorf("poking child: %+v %v", s, s.Problems)
	}
	// touching the parent's edge is not strictly inside
	l = nestedPair()
	outer := l.Outlines[0].Rects[0]
	l.Outlines[1].Rects = []graphlayout.Rect{orect(outer.X, outer.Y+60, outer.X+100, outer.Y+outer.Height-60)}
	if s := scoreOf(l); s.NotNested != 1 {
		t.Errorf("flush child: %+v", s)
	}
}

func TestCardsOffTheirGroup(t *testing.T) {
	// a card of an unrelated group inside the outline
	l := nestedPair()
	l.Layout.Nodes = append(l.Layout.Nodes, graphlayout.PositionedNode{Node: graphlayout.Node{ID: "x"}, X: 0, Y: 280})
	if s := scoreOf(l); s.CardsOffGroup != 1 {
		t.Errorf("foreign card: %+v %v", s, s.Problems)
	}
	// a member outside it
	l = nestedPair()
	l.Outlines[1].Rects = []graphlayout.Rect{orect(500, 500, 600, 600)}
	if s := scoreOf(l); s.CardsOffGroup != 1 {
		t.Errorf("member outside: %+v %v", s, s.Problems)
	}
}

func TestPolygonFault(t *testing.T) {
	rects := []graphlayout.Rect{orect(0, 0, 4, 10), orect(0, 10, 12, 18)}
	pt := func(v ...float64) []graphlayout.Point {
		var out []graphlayout.Point
		for i := 0; i < len(v); i += 2 {
			out = append(out, graphlayout.Point{v[i], v[i+1]})
		}
		return out
	}
	tests := []struct {
		name string
		poly []graphlayout.Point
		want string
	}{
		{"the union", graphlayout.Polygon(rects), ""},
		{"too few corners", pt(0, 0, 4, 0, 4, 10), "fewer than four corners"},
		{"a slanted side", pt(0, 0, 4, 1, 4, 10, 0, 10), "a slanted side"},
		{"a corner twice", pt(0, 0, 4, 0, 4, 10, 4, 0), "a corner twice"},
		{"counterclockwise", pt(0, 0, 0, 18, 12, 18, 12, 10, 4, 10, 4, 0), "not clockwise"},
		{"a piece left out", pt(0, 0, 4, 0, 4, 10, 0, 10), "not the union of the rectangles"},
		{"sides that cross", pt(0, 0, 10, 0, 10, 6, 4, 6, 4, 8, 12, 8, 12, 4, 0, 4), "sides that cross or touch"},
	}
	for _, tc := range tests {
		if got := polygonFault(tc.poly, rects); got != tc.want {
			t.Errorf("%s: fault %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Every outline of a laid out drawing has its polygon, and it is closed and simple (the corpus test counts it in OutlineBroken).
func TestLayGivesPolygons(t *testing.T) {
	fixtures, err := Load(corpusDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		for _, p := range Profiles(f) {
			l, err := Lay(p)
			if err != nil {
				t.Fatal(err)
			}
			for _, ol := range l.Outlines {
				if len(ol.Rects) > 0 && len(ol.Polygon) == 0 {
					t.Errorf("%s: outline %q has no polygon", p.Name, ol.Key)
				}
			}
		}
	}
}
