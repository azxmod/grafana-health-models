package graphlayout

import "testing"

// A top row that reaches the corner of the "Powered by AzX" badge moves the graph down, so no card is under the badge;
// a graph clear of the corner is centered as before.
func TestFitKeepsCardsOutOfTheBadgeCorner(t *testing.T) {
	var roots []Node
	var links []Edge
	for i := 0; i < 9; i++ {
		prev := ""
		for d := 0; d < 9; d++ {
			id := string(rune('a'+i)) + string(rune('0'+d))
			roots = append(roots, Node{id, id, "Healthy"})
			if prev != "" {
				links = append(links, Edge{prev, id})
			}
			prev = id
		}
	}
	// nine chains side by side: a wide, deep graph whose top row reaches the corner
	wide := Graph(roots, links, PanelOptions())
	levels, widest := wide.Shape()
	plain := fit(Rect{0, 0, wide.Width, wide.Height}, ImageWidth, float64(ShapeHeight(levels, widest)), 0)
	if !underBadge(wide, plain) {
		t.Fatal("the test graph doesn't reach the badge when centered; make its top row wider")
	}
	if f := Fit(wide); underBadge(wide, f) || f.OriginY <= plain.OriginY {
		t.Errorf("fitted %+v: a card is under the badge, or the graph didn't move down from %+v", f, plain)
	}

	// an outline that reaches past the cards' box is in the frame: its far corners are inside the image
	out := []Outline{{Polygon: []Point{{-24, -10}, {wide.Width + 30, -10}, {wide.Width + 30, wide.Height + 40}, {-24, wide.Height + 40}}}}
	o := FitOutlines(wide, out)
	if o.Scale >= Fit(wide).Scale {
		t.Errorf("scale %v with the outline, %v without: the frame ignores the outline", o.Scale, Fit(wide).Scale)
	}
	if x := o.OriginX - 24*o.Scale; x < 0 {
		t.Errorf("the outline's left side is at %v, outside the image", x)
	}
	if x := o.OriginX + (wide.Width+30)*o.Scale; x > ImageWidth {
		t.Errorf("the outline's right side is at %v, outside the image", x)
	}

	small := Graph([]Node{{"a", "A", "Healthy"}, {"b", "B", "Healthy"}}, []Edge{{"a", "b"}}, PanelOptions())
	levels, widest = small.Shape()
	if got, want := Fit(small), fit(Rect{0, 0, small.Width, small.Height}, ImageWidth, float64(ShapeHeight(levels, widest)), 0); got != want {
		t.Errorf("a graph clear of the badge moved: %+v, want %+v", got, want)
	}
}
