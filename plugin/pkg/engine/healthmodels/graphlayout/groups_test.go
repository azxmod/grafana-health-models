package graphlayout

import "testing"

// The cards of an opened nested model (ids "a|name") are kept apart from their neighbors by the room of the frame
// around them: more than the plain gap, per frame boundary.
func TestNestedModelsKeepTheirFramesApart(t *testing.T) {
	nodes := []Node{{ID: "root"}, {ID: "a"}, {ID: "b"},
		{ID: "a|x"}, {ID: "a|y"}, {ID: "b|x"}}
	edges := []Edge{{"root", "a"}, {"root", "b"}, {"a", "a|x"}, {"a", "a|y"}, {"b", "b|x"}}
	o := withPathOrigins(PanelOptions(), nodes)
	l := Graph(nodes, edges, o)
	x := map[string]float64{}
	for _, n := range l.Nodes {
		x[n.ID] = n.X
	}
	plain := o.CardWidth + o.HGap
	if got := x["a|y"] - x["a|x"]; got < plain-0.01 || got > plain+0.01 {
		t.Errorf("cards of one nested model are %v apart, want the plain %v", got, plain)
	}
	// The last card of a's model and the first of b's are in two frames: a frame boundary each
	if got, want := x["b|x"]-x["a|y"], plain+2*o.GroupGap; got < want-0.01 {
		t.Errorf("cards of two nested models are %v apart, want at least %v", got, want)
	}
}

func TestGroupBoundaries(t *testing.T) {
	ids := []string{"a", "b", "a|x", "a|y", "b|x", "a|b|x", "c", "~up|m|p", "~up|n|q"}
	var nodes []Node
	for _, id := range ids {
		nodes = append(nodes, Node{ID: id})
	}
	g := &graph{groups: NewGroups(withPathOrigins(Options{}, nodes).Origins, nodeIDs(nodes))}
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"a", "b", 0}, {"a", "a|x", 1}, {"a|x", "a|y", 0}, {"a|x", "b|x", 2}, {"a|b|x", "a|y", 1}, {"a|b|x", "c", 2},
		// the models above are one level in, each in its own model
		{"~up|m|p", "~up|n|q", 2}, {"~up|m|p", "a", 2},
	} {
		if got := g.groupBoundaries(c.a, c.b); got != c.want {
			t.Errorf("groupBoundaries(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// Names with the key separator in them, at several levels, lay out as the same graph with plain names: the spacing,
// the rows, the frames and the links are the same, because only the cards' origins say what is in what.
func TestNamesWithABarLayOutAsPlainNames(t *testing.T) {
	plain := []Node{{ID: "root"}, {ID: "a"}, {ID: "b"}, {ID: "a/x"}, {ID: "a/y"}, {ID: "a/y/z"}, {ID: "b/x"}}
	edges := []Edge{{"root", "a"}, {"root", "b"}, {"a", "a/x"}, {"a", "a/y"}, {"a/y", "a/y/z"}, {"b", "b/x"}}
	// the same graph, each name holding a bar: the own entities too, at every level of nesting
	barred := map[string]string{"root": "ro|ot", "a": "a|1", "b": "b|2", "a/x": "x|x", "a/y": "y|y", "a/y/z": "z|z", "b/x": "x|b"}
	origin := func(id, parent string, kind string) Origin { return Origin{ID: id, Kind: kind, Parent: parent} }
	plainOrigins := []Origin{origin("a/x", "a", KindNested), origin("a/y", "a", KindNested), origin("a/y/z", "a/y", KindNested), origin("b/x", "b", KindNested)}
	var barredNodes []Node
	var barredEdges []Edge
	var barredOrigins []Origin
	for _, n := range plain {
		barredNodes = append(barredNodes, Node{ID: barred[n.ID]})
	}
	for _, e := range edges {
		barredEdges = append(barredEdges, Edge{barred[e.Source], barred[e.Target]})
	}
	for _, o := range plainOrigins {
		barredOrigins = append(barredOrigins, origin(barred[o.ID], barred[o.Parent], o.Kind))
	}
	for _, rows := range []bool{false, true} {
		o := PanelOptions()
		o.ContextRows = rows
		want := o
		want.Origins = plainOrigins
		got := o
		got.Origins = barredOrigins
		lw, lg := Graph(plain, edges, want), Graph(barredNodes, barredEdges, got)
		if len(lw.Nodes) != len(lg.Nodes) || lw.Width != lg.Width || lw.Height != lg.Height {
			t.Fatalf("contextRows %v: size %vx%v, want %vx%v", rows, lg.Width, lg.Height, lw.Width, lw.Height)
		}
		for i := range lw.Nodes {
			a, b := lw.Nodes[i], lg.Nodes[i]
			if barred[a.ID] != b.ID || a.X != b.X || a.Y != b.Y || a.Depth != b.Depth {
				t.Errorf("contextRows %v: %s at %v,%v row %d, with a bar in the name %v,%v row %d", rows, a.ID, a.X, a.Y, a.Depth, b.X, b.Y, b.Depth)
			}
		}
		for i := range lw.Edges {
			if len(lw.Edges[i].Points) != len(lg.Edges[i].Points) {
				t.Errorf("contextRows %v: link %d has %d points, want %d", rows, i, len(lg.Edges[i].Points), len(lw.Edges[i].Points))
			}
		}
		ow, og := Outlines(lw, plainOrigins, want, rows), Outlines(lg, barredOrigins, got, rows)
		if len(ow) != len(og) {
			t.Fatalf("contextRows %v: %d outlines, want %d", rows, len(og), len(ow))
		}
		for i := range ow {
			if len(ow[i].Rects) != len(og[i].Rects) || ow[i].Rects[0] != og[i].Rects[0] {
				t.Errorf("contextRows %v: outline %d is %+v, want %+v", rows, i, og[i].Rects, ow[i].Rects)
			}
		}
	}
}
