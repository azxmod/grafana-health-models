package graphlayout

import (
	"math"
	"slices"
	"testing"
)

func crossesCard(e RoutedEdge, n PositionedNode) bool {
	for i := 0; i+1 < len(e.Points); i++ {
		if segmentHitsCard(e.Points[i], e.Points[i+1], n, small) {
			return true
		}
	}
	return false
}

// lanesOf are the heights of the horizontal runs of a link.
func lanesOf(e RoutedEdge) []float64 {
	var ys []float64
	for i := 1; i < len(e.Points); i++ {
		if e.Points[i][1] == e.Points[i-1][1] && e.Points[i][0] != e.Points[i-1][0] {
			ys = append(ys, e.Points[i][1])
		}
	}
	return ys
}

func TestNeighborsOnARowAreDrawnSideToSide(t *testing.T) {
	// a and b hang off the root, side by side; a also depends on b
	l := Graph(nodesOf("root", "a", "b", "a-part", "b-part"),
		edgesOf("root", "a", "root", "b", "a", "b", "a", "a-part", "b", "b-part"), small)
	for id, depth := range map[string]int{"a": 1, "b": 1, "a-part": 2, "b-part": 2} {
		if pos(l, id).Depth != depth {
			t.Errorf("%s on row %d, want %d", id, pos(l, id).Depth, depth)
		}
	}
	a, b := pos(l, "a"), pos(l, "b")
	side := 1.0
	if b.X < a.X {
		side = -1
	}
	e := route(l, "a", "b")
	if !e.Peer || len(e.Points) != 2 || e.Points[0] != (Point{a.X + side*50, a.Y}) || e.Points[1] != (Point{b.X - side*50, b.Y}) {
		t.Errorf("link a->b %v peer %v, want side to side", e.Points, e.Peer)
	}
	for _, n := range l.Nodes {
		if crossesCard(e, n) {
			t.Errorf("link a->b crosses %s", n.ID)
		}
	}
	// the two ends are pulled next to each other
	if d := math.Abs(a.X - b.X); !near(d, small.CardWidth+small.HGap) {
		t.Errorf("a and b are %v apart, want %v", d, small.CardWidth+small.HGap)
	}
}

func TestLinkAroundClimbsWhereNoNeighborLinkCrosses(t *testing.T) {
	// a, b and c hang off the root; b depends on its neighbor c; a-part, below a, depends on c too
	l := Graph(nodesOf("root", "a", "b", "c", "a-part"),
		edgesOf("root", "a", "root", "b", "root", "c", "b", "c", "a", "a-part", "a-part", "c"), small)
	across, around := route(l, "b", "c"), route(l, "a-part", "c")
	if len(across.Points) != 2 {
		t.Fatalf("link b->c %v", across.Points)
	}
	x1, x2, y := across.Points[0][0], across.Points[1][0], across.Points[0][1]
	for i := 1; i < len(around.Points); i++ {
		p, q := around.Points[i-1], around.Points[i]
		if p[0] == q[0] && p[0] > math.Min(x1, x2) && p[0] < math.Max(x1, x2) && math.Min(p[1], q[1]) < y && math.Max(p[1], q[1]) > y {
			t.Errorf("link a-part->c climbs at %v through link b->c", p[0])
		}
	}
	for _, n := range l.Nodes {
		if crossesCard(around, n) {
			t.Errorf("link a-part->c crosses %s", n.ID)
		}
	}
}

func TestLinkFurtherAlongTheRowGoesAround(t *testing.T) {
	// a, b and c hang off the root and depend on each other in a triangle: two pairs are neighbors, the third has a card
	// between its ends
	l := Graph(nodesOf("root", "a", "b", "c", "a-part", "c-part"),
		edgesOf("root", "a", "root", "b", "root", "c", "a", "b", "b", "c", "a", "c", "a", "a-part", "c", "c-part"), small)
	var link RoutedEdge
	for _, e := range l.Edges {
		if e.Peer && len(e.Points) > 2 {
			link = e
		}
	}
	if link.Points == nil {
		t.Fatal("no link goes around")
	}
	from, to := pos(l, link.Source), pos(l, link.Target)
	var mid float64
	for _, id := range []string{"a", "b", "c"} {
		if id != link.Source && id != link.Target {
			mid = pos(l, id).X
		}
	}
	if !(math.Min(from.X, to.X) < mid && mid < math.Max(from.X, to.X)) {
		t.Errorf("no card between %v and %v (%v)", from.X, to.X, mid)
	}
	// out of the bottom, below the row and above the next one, up beside the target and into its top
	if link.Points[0] != (Point{from.X, from.Y + 20}) || link.Points[len(link.Points)-1] != (Point{to.X, to.Y - 20}) {
		t.Errorf("link %v does not leave the bottom and enter the top", link.Points)
	}
	for _, p := range link.Points {
		if p[1] >= pos(l, "a-part").Y-20 || p[1] <= pos(l, "root").Y+20 {
			t.Errorf("point %v is not in the gaps above and below the row", p)
		}
	}
	for _, n := range l.Nodes {
		if crossesCard(link, n) {
			t.Errorf("the link crosses %s", n.ID)
		}
	}
	// its own lanes, apart from the links one row down
	var others []float64
	for _, e := range l.Edges {
		if e.Source != link.Source || e.Target != link.Target {
			others = append(others, lanesOf(e)...)
		}
	}
	for _, y := range lanesOf(link) {
		if slices.Contains(others, y) {
			t.Errorf("lane %v is shared with another link", y)
		}
	}
}

func TestLinkToAHigherRowEntersTheTargetTop(t *testing.T) {
	// deep hangs below a, and also depends on b, which is on the row above it
	l := Graph(nodesOf("root", "a", "b", "deep", "b-part"),
		edgesOf("root", "a", "root", "b", "a", "deep", "b", "b-part", "deep", "b"), small)
	link, b := route(l, "deep", "b"), pos(l, "b")
	if link.Peer || link.Points[len(link.Points)-1] != (Point{b.X, b.Y - 20}) {
		t.Errorf("link %v peer %v", link.Points, link.Peer)
	}
	for _, n := range l.Nodes {
		if crossesCard(link, n) {
			t.Errorf("the link crosses %s", n.ID)
		}
	}
	if l.Height <= pos(l, "deep").Y+20 {
		t.Errorf("height %v leaves no room below the last row", l.Height)
	}
}

func TestParentsWithOtherChildrenKeepTheirOwnEntryAndLane(t *testing.T) {
	// root -> a, b, c; a -> x, y; b -> x, y (the same children as a); c -> y
	l := Graph(nodesOf("root", "a", "b", "c", "x", "y"),
		edgesOf("root", "a", "root", "b", "root", "c", "a", "x", "a", "y", "b", "x", "b", "y", "c", "y"), small)
	entry := func(s, t string) float64 { p := route(l, s, t).Points; return p[len(p)-1][0] }
	lane := func(s, t string) float64 { return route(l, s, t).Points[1][1] }
	for _, e := range l.Edges {
		s, tg := pos(l, e.Source), pos(l, e.Target)
		if e.Points[0] != (Point{s.X, s.Y + 20}) || e.Points[len(e.Points)-1][1] != tg.Y-20 {
			t.Errorf("link %s->%s %v does not run from the bottom to the top", e.Source, e.Target, e.Points)
		}
	}
	if entry("a", "x") != entry("b", "x") || entry("a", "y") != entry("b", "y") || lane("a", "x") != lane("b", "x") {
		t.Errorf("a and b, with the same children, do not share a junction")
	}
	if entry("c", "y") == entry("a", "y") || lane("c", "y") == lane("a", "y") {
		t.Errorf("c leads to y besides other parents and shares an entry point or a lane with a")
	}
}

// A lane several parents' links share stays short: the longest stretch of one height used by two or more parents.
func TestSharedLanesStayShort(t *testing.T) {
	for name, fx := range loadFixtures(t) {
		l := Graph(fx.nodeList(), fx.edgeList(), withPathOrigins(PanelOptions(), fx.nodeList()))
		type run struct {
			from, to float64
			source   string
		}
		byY := map[float64][]run{}
		for _, e := range l.Edges {
			for i := 1; i < len(e.Points); i++ {
				p, q := e.Points[i-1], e.Points[i]
				if p[1] == q[1] && p[0] != q[0] {
					byY[p[1]] = append(byY[p[1]], run{math.Min(p[0], q[0]), math.Max(p[0], q[0]), e.Source})
				}
			}
		}
		longest := 0.0
		for _, runs := range byY {
			var shared []run
			for _, r := range runs {
				if slices.ContainsFunc(runs, func(o run) bool { return o.source != r.source }) {
					shared = append(shared, r)
				}
			}
			slices.SortFunc(shared, func(a, b run) int { return int(a.from - b.from) })
			for i := 0; i < len(shared); {
				from, to := shared[i].from, shared[i].to
				for i++; i < len(shared) && shared[i].from <= to; i++ {
					to = math.Max(to, shared[i].to)
				}
				longest = math.Max(longest, to-from)
			}
		}
		if limit := 2 * (PanelOptions().CardWidth + PanelOptions().HGap); longest > limit {
			t.Errorf("%s: a shared lane runs %v, at most %v", name, longest, limit)
		}
	}
}

// A chain of only children runs straight down, when nothing is in the way.
func TestChainOfOnlyChildrenStaysStraight(t *testing.T) {
	l := Graph(nodesOf("root", "orders", "other", "queue", "dead-letter", "more"),
		edgesOf("root", "orders", "root", "other", "orders", "queue", "queue", "dead-letter", "other", "more"), small)
	if pos(l, "queue").X != pos(l, "orders").X || pos(l, "dead-letter").X != pos(l, "queue").X {
		t.Errorf("orders %v, queue %v, dead-letter %v", pos(l, "orders").X, pos(l, "queue").X, pos(l, "dead-letter").X)
	}
}
