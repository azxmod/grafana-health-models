package layoutscore

import (
	"math"
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The outline checks judge by the group tree (who is nested in whom, from the fixture's kinds and parent keys), on the
// real geometry: the union of an outline's rectangles. A bounding box says nothing about a stepped outline.
const (
	// OutlineClearance is how near two outlines of unrelated groups may come before they count as touching
	OutlineClearance = 4.0
	// NestMargin is how far a nested group's outline must be inside its parent's (strictly inside)
	NestMargin = 1.0
)

// group is an outline with its place in the group tree.
type group struct {
	key     string
	rects   []rect
	members map[string]bool
	parent  string // the key of the group that nests this one; hasUp says there is one
	hasUp   bool
	polygon []graphlayout.Point // the outline as the panel and the image draw it; nil in a drawing made by hand
	source  []graphlayout.Rect
}

// outlines scores every outline check of a laid out drawing: OutlineBroken, SiblingOverlap, NotNested, CardsOffGroup.
func outlines(s *Score, l Laid) {
	o := l.Profile.Options
	tree := groupsOf(l)
	byKey := map[string]*group{}
	var groups []*group
	for _, ol := range l.Outlines {
		g := &group{key: ol.Key, members: map[string]bool{}, polygon: ol.Polygon, source: ol.Rects}
		for _, q := range ol.Rects {
			if r := fromOutline(q); r.w() > eps && r.h() > eps {
				g.rects = append(g.rects, r)
			}
		}
		for _, id := range ol.Members {
			g.members[id] = true
		}
		// the group that nests this one is the group of the entity that opened it
		if gr, ok := tree.Group(ol.Key); ok && gr.Kind != graphlayout.KindOwn {
			g.parent, g.hasUp = gr.Parent, true
		}
		byKey[ol.Key] = g
		groups = append(groups, g)
	}
	// related: one is a nested group of the other, through nested openers (the model's own outline holds its own
	// cards only: the groups below it hang under it, they are not inside it)
	nestedIn := func(a, b *group) bool {
		for cur, n := a, 0; cur.hasUp && cur.parent != "" && n < len(groups); n++ {
			cur = byKey[cur.parent]
			if cur == nil {
				return false
			}
			if cur == b {
				return true
			}
		}
		return false
	}
	for _, g := range groups {
		if len(g.rects) == 0 {
			continue
		}
		if n := brokenness(g.rects); n > 0 {
			s.OutlineBroken += n
			s.Problems = append(s.Problems, Spot{"outlineBroken", bounds(g.rects), g.key})
		} else if g.polygon != nil {
			if why := polygonFault(g.polygon, g.source); why != "" {
				s.OutlineBroken++
				s.Problems = append(s.Problems, Spot{"outlinePolygon", bounds(g.rects), g.key + ": " + why})
			}
		}
		if g.hasUp && g.parent != "" {
			if p := byKey[g.parent]; p != nil && len(p.rects) > 0 {
				for _, r := range g.rects {
					if !covered(p.rects, r.grow(NestMargin)) {
						s.NotNested++
						s.Problems = append(s.Problems, Spot{"notNested", bounds(g.rects), g.key + " in " + g.parent})
						break
					}
				}
			}
		}
		for _, n := range l.Layout.Nodes {
			c := cardRect(n, o)
			switch in := g.members[n.ID]; {
			case in && !covered(g.rects, c):
				s.CardsOffGroup++
				s.Problems = append(s.Problems, Spot{"cardsOffGroup", c, n.ID + " outside " + g.key})
			case !in && slices.ContainsFunc(g.rects, func(r rect) bool { return meets(r, c) }):
				s.CardsOffGroup++
				s.Problems = append(s.Problems, Spot{"cardsOffGroup", c, n.ID + " inside " + g.key})
			}
		}
	}
	for i, a := range groups {
		for _, b := range groups[i+1:] {
			if len(a.rects) == 0 || len(b.rects) == 0 || nestedIn(a, b) || nestedIn(b, a) {
				continue
			}
			if box, near := nearest(a.rects, b.rects); near {
				s.SiblingOverlap++
				s.Problems = append(s.Problems, Spot{"siblingOverlap", box, a.key + " / " + b.key})
			}
		}
	}
}

func bounds(rs []rect) rect {
	b := rs[0]
	for _, r := range rs[1:] {
		b = rect{math.Min(b.x0, r.x0), math.Min(b.y0, r.y0), math.Max(b.x1, r.x1), math.Max(b.y1, r.y1)}
	}
	return b
}

// nearest says whether two outlines overlap or come nearer than OutlineClearance, and the box of the two rectangles that do.
func nearest(a, b []rect) (rect, bool) {
	for _, p := range a {
		for _, q := range b {
			if meets(p, q) || distance(p, q) < OutlineClearance {
				return bounds([]rect{p, q}), true
			}
		}
	}
	return rect{}, false
}

// cells is the union of rectangles on the grid their edges make: the filled cells.
type cells struct {
	xs, ys []float64
	fill   [][]bool // fill[row][col]
}

func axis(rs []rect, y bool) []float64 {
	var v []float64
	for _, r := range rs {
		if y {
			v = append(v, r.y0, r.y1)
		} else {
			v = append(v, r.x0, r.x1)
		}
	}
	slices.Sort(v)
	return slices.CompactFunc(v, func(a, b float64) bool { return math.Abs(a-b) < 1e-6 })
}

func gridOf(rs []rect) cells {
	c := cells{xs: axis(rs, false), ys: axis(rs, true)}
	c.fill = make([][]bool, len(c.ys)-1)
	for j := range c.fill {
		c.fill[j] = make([]bool, len(c.xs)-1)
		my := (c.ys[j] + c.ys[j+1]) / 2
		for i := range c.fill[j] {
			mx := (c.xs[i] + c.xs[i+1]) / 2
			c.fill[j][i] = slices.ContainsFunc(rs, func(r rect) bool { return r.x0 < mx && mx < r.x1 && r.y0 < my && my < r.y1 })
		}
	}
	return c
}

// brokenness is how far a union of rectangles is from one closed, simple region: the pieces beyond the first, the holes,
// and the corners where two cells meet only at a point.
func brokenness(rs []rect) int {
	c := gridOf(rs)
	h, w := len(c.fill), len(c.fill[0])
	// a ring of empty cells round the grid, so the outside is one piece
	at := func(j, i int) bool { return j >= 0 && j < h && i >= 0 && i < w && c.fill[j][i] }
	flood := func(fill bool) int {
		seen := map[[2]int]bool{}
		n := 0
		for j := -1; j <= h; j++ {
			for i := -1; i <= w; i++ {
				if at(j, i) != fill || seen[[2]int{j, i}] {
					continue
				}
				n++
				stack := [][2]int{{j, i}}
				seen[[2]int{j, i}] = true
				for len(stack) > 0 {
					p := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
						q := [2]int{p[0] + d[0], p[1] + d[1]}
						if q[0] < -1 || q[0] > h || q[1] < -1 || q[1] > w || seen[q] || at(q[0], q[1]) != fill {
							continue
						}
						seen[q] = true
						stack = append(stack, q)
					}
				}
			}
		}
		return n
	}
	n := flood(true) - 1 + flood(false) - 1
	for j := -1; j < h; j++ {
		for i := -1; i < w; i++ {
			a, b, d, e := at(j, i), at(j, i+1), at(j+1, i), at(j+1, i+1)
			if (a && e && !b && !d) || (b && d && !a && !e) {
				n++
			}
		}
	}
	return max(n, 0)
}

// covered is whether the rectangles cover r completely.
func covered(rs []rect, r rect) bool {
	c := gridOf(append(slices.Clone(rs), r))
	for j := range c.fill {
		for i := range c.fill[j] {
			mx, my := (c.xs[i]+c.xs[i+1])/2, (c.ys[j]+c.ys[j+1])/2
			if r.x0 < mx && mx < r.x1 && r.y0 < my && my < r.y1 && !slices.ContainsFunc(rs, func(q rect) bool { return q.x0 < mx && mx < q.x1 && q.y0 < my && my < q.y1 }) {
				return false
			}
		}
	}
	return true
}
