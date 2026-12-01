package layoutscore

import (
	"math"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// polygonFault says what is wrong with the polygon of an outline, "" when it is closed and simple: at least four
// corners, no corner twice, every side along an axis and every corner a turn, no two sides that cross or touch (but
// the neighbors at their shared corner), clockwise, and the area of the union of the outline's rectangles (so no piece
// and no hole was left out).
func polygonFault(poly []graphlayout.Point, rects []graphlayout.Rect) string {
	n := len(poly)
	if n < 4 {
		return "fewer than four corners"
	}
	seen := map[graphlayout.Point]bool{}
	for _, p := range poly {
		if seen[p] {
			return "a corner twice"
		}
		seen[p] = true
	}
	for i, p := range poly {
		q, r := poly[(i+1)%n], poly[(i+2)%n]
		if p[0] != q[0] && p[1] != q[1] {
			return "a slanted side"
		}
		if (q[0]-p[0])*(r[1]-q[1])-(q[1]-p[1])*(r[0]-q[0]) == 0 {
			return "a corner that is no turn"
		}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if j == i+1 || (i == 0 && j == n-1) {
				continue
			}
			if sidesTouch(poly[i], poly[(i+1)%n], poly[j], poly[(j+1)%n]) {
				return "sides that cross or touch"
			}
		}
	}
	area := graphlayout.PolygonArea(poly)
	if area <= 0 {
		return "not clockwise"
	}
	union := 0.0
	for _, l := range graphlayout.Union(rects) {
		union += graphlayout.PolygonArea(l)
	}
	if math.Abs(union-area) > 1e-6 {
		return "not the union of the rectangles"
	}
	return ""
}

// sidesTouch is whether two axis-aligned sides share a point.
func sidesTouch(a, b, c, d graphlayout.Point) bool {
	return math.Max(math.Min(a[0], b[0]), math.Min(c[0], d[0])) <= math.Min(math.Max(a[0], b[0]), math.Max(c[0], d[0])) &&
		math.Max(math.Min(a[1], b[1]), math.Min(c[1], d[1])) <= math.Min(math.Max(a[1], b[1]), math.Max(c[1], d[1]))
}
