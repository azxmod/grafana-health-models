package graphlayout

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

// outlineSnap is the grid the rectangles of an outline are snapped to before the union, so rectangles that touch only up
// to float error meet exactly.
const outlineSnap = 0.5

func snapTo(v float64) float64 { return math.Floor(v/outlineSnap+0.5) * outlineSnap }

// Union is the boundary of the union of the rectangles: one closed loop of corner points for each separate piece (or
// hole), clockwise on screen (y down), starting at the top left corner, with no point on a straight stretch. The
// rectangles are snapped to 0.5 first (a gap or overlap of float error closes) and rectangles with no area left are
// dropped. Where two parts touch only at a corner, their loops are kept apart.
func Union(rects []Rect) [][]Point {
	type rc struct{ x0, y0, x1, y1 float64 }
	var rs []rc
	var xs, ys []float64
	for _, r := range rects {
		x0, y0 := snapTo(r.X), snapTo(r.Y)
		x1, y1 := snapTo(r.X+r.Width), snapTo(r.Y+r.Height)
		if x1 > x0 && y1 > y0 {
			rs = append(rs, rc{x0, y0, x1, y1})
			xs, ys = append(xs, x0, x1), append(ys, y0, y1)
		}
	}
	if len(rs) == 0 {
		return nil
	}
	xs, ys = uniqueSorted(xs), uniqueSorted(ys)
	filled := func(i, j int) bool {
		if i < 0 || j < 0 || i >= len(xs)-1 || j >= len(ys)-1 {
			return false
		}
		return slices.ContainsFunc(rs, func(r rc) bool { return r.x0 <= xs[i] && xs[i+1] <= r.x1 && r.y0 <= ys[j] && ys[j+1] <= r.y1 })
	}
	// Directed edges along the cells' borders, the filled cell on the right of travel (clockwise)
	edges := map[Point][]Point{}
	for i := 0; i < len(xs)-1; i++ {
		for j := 0; j < len(ys)-1; j++ {
			if !filled(i, j) {
				continue
			}
			x0, x1, y0, y1 := xs[i], xs[i+1], ys[j], ys[j+1]
			if !filled(i, j-1) {
				edges[Point{x0, y0}] = append(edges[Point{x0, y0}], Point{x1, y0})
			}
			if !filled(i+1, j) {
				edges[Point{x1, y0}] = append(edges[Point{x1, y0}], Point{x1, y1})
			}
			if !filled(i, j+1) {
				edges[Point{x1, y1}] = append(edges[Point{x1, y1}], Point{x0, y1})
			}
			if !filled(i-1, j) {
				edges[Point{x0, y1}] = append(edges[Point{x0, y1}], Point{x0, y0})
			}
		}
	}
	starts := make([]Point, 0, len(edges))
	for p := range edges {
		starts = append(starts, p)
	}
	slices.SortFunc(starts, comparePoints)
	var loops [][]Point
	for _, start := range starts {
		for len(edges[start]) > 0 {
			out := edges[start]
			next := out[len(out)-1]
			edges[start] = out[:len(out)-1]
			prev, loop := start, []Point{start}
			for next != start {
				loop = append(loop, next)
				outs := edges[next]
				if len(outs) == 0 {
					break
				}
				k := rightMost(prev, next, outs)
				following := outs[k]
				edges[next] = slices.Delete(slices.Clone(outs), k, k+1)
				prev, next = next, following
			}
			loops = append(loops, corners(loop))
		}
	}
	return loops
}

func comparePoints(a, b Point) int {
	if c := cmp.Compare(a[1], b[1]); c != 0 {
		return c
	}
	return cmp.Compare(a[0], b[0])
}

func uniqueSorted(v []float64) []float64 {
	slices.Sort(v)
	return slices.Compact(v)
}

// rightMost is which of the edges leaving at (reached from prev) turns most to the right on screen: the walk keeps parts
// that touch only at a corner apart.
func rightMost(prev, at Point, out []Point) int {
	best, bestCross := 0, math.Inf(-1)
	for i, c := range out {
		if cross := (at[0]-prev[0])*(c[1]-at[1]) - (at[1]-prev[1])*(c[0]-at[0]); cross > bestCross {
			best, bestCross = i, cross
		}
	}
	return best
}

// corners drops the points on a straight stretch and starts the loop at its top left point.
func corners(loop []Point) []Point {
	var out []Point
	n := len(loop)
	for i, p := range loop {
		a, b := loop[(i+n-1)%n], loop[(i+1)%n]
		if (p[0]-a[0])*(b[1]-p[1])-(p[1]-a[1])*(b[0]-p[0]) != 0 {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	first := 0
	for i, p := range out {
		if comparePoints(p, out[first]) < 0 {
			first = i
		}
	}
	return append(slices.Clone(out[first:]), out[:first]...)
}

// Polygon is the outline of the rectangles as one closed polygon: the corner points of the union's largest piece,
// clockwise, snapped to 0.5. Rects that Union keeps in several pieces or with holes are the layout's fault, which the
// layout score reports (outlinePolygon); the polygon is then the largest piece.
func Polygon(rects []Rect) []Point {
	var best []Point
	bestArea := -1.0
	for _, l := range Union(rects) {
		if a := PolygonArea(l); a > bestArea {
			best, bestArea = l, a
		}
	}
	return best
}

// RoundedPath is the SVG path of a polygon with every corner rounded by radius (less where a side is short: a corner
// takes at most half of each side). The panel (src/panel/outlinePath.ts) and the image draw an outline with this rule, so
// a group looks the same in both.
func RoundedPath(poly []Point, radius float64) string {
	n := len(poly)
	if n < 3 {
		return ""
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	var b strings.Builder
	for i, p := range poly {
		a, c := poly[(i+n-1)%n], poly[(i+1)%n]
		lenIn, lenOut := math.Hypot(p[0]-a[0], p[1]-a[1]), math.Hypot(c[0]-p[0], c[1]-p[1])
		r := math.Min(radius, math.Min(lenIn/2, lenOut/2))
		fromX, fromY := p[0]+(a[0]-p[0])/lenIn*r, p[1]+(a[1]-p[1])/lenIn*r
		toX, toY := p[0]+(c[0]-p[0])/lenOut*r, p[1]+(c[1]-p[1])/lenOut*r
		sweep := "0"
		if (p[0]-a[0])*(c[1]-p[1])-(p[1]-a[1])*(c[0]-p[0]) > 0 {
			sweep = "1"
		}
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		b.WriteString(cmd + num(fromX) + " " + num(fromY) + "A" + num(r) + " " + num(r) + " 0 0 " + sweep + " " + num(toX) + " " + num(toY))
	}
	return b.String() + "Z"
}

// PolygonArea is the signed area of a polygon: positive clockwise on screen (y down).
func PolygonArea(p []Point) float64 {
	s := 0.0
	for i, a := range p {
		b := p[(i+1)%len(p)]
		s += a[0]*b[1] - b[0]*a[1]
	}
	return s / 2
}
