package graphlayout

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// JumpRadius is the radius of a line jump, in graph units: three stroke widths.
const JumpRadius = 6.0

// Crossings is the x of each place where a horizontal segment of the link at index crosses a vertical segment of
// another link, strictly inside both, by the horizontal segment's index. The horizontal segment
// always hops. Links that meet on purpose touch at a segment's end, never inside both. Crossings closer than an arc
// to a segment's end or to each other are left plain.
func Crossings(edges []RoutedEdge, index int) map[int][]float64 {
	points := edges[index].Points
	out := map[int][]float64{}
	for s := 0; s+1 < len(points); s++ {
		x1, y1 := points[s][0], points[s][1]
		x2, y2 := points[s+1][0], points[s+1][1]
		if y1 != y2 || x1 == x2 {
			continue
		}
		lo, hi := min(x1, x2), max(x1, x2)
		var xs []float64
		for o, other := range edges {
			if o == index {
				continue
			}
			for t := 0; t+1 < len(other.Points); t++ {
				vx1, vy1 := other.Points[t][0], other.Points[t][1]
				vx2, vy2 := other.Points[t+1][0], other.Points[t+1][1]
				if vx1 != vx2 || vy1 == vy2 {
					continue
				}
				if vx1 > lo+JumpRadius && vx1 < hi-JumpRadius && y1 > min(vy1, vy2) && y1 < max(vy1, vy2) {
					xs = append(xs, vx1)
				}
			}
		}
		slices.Sort(xs)
		var fit []float64
		for i, cx := range xs {
			if i == 0 || cx-xs[i-1] >= 2*JumpRadius {
				fit = append(fit, cx)
			}
		}
		if len(fit) > 0 {
			out[s] = fit
		}
	}
	return out
}

// num writes a number as JavaScript does.
func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// LinkPath is the SVG path of the link at index: a polyline with an arc over each crossing.
func LinkPath(edges []RoutedEdge, index int) string {
	points := edges[index].Points
	jumps := Crossings(edges, index)
	r := JumpRadius
	var d strings.Builder
	fmt.Fprintf(&d, "M%s,%s", num(points[0][0]), num(points[0][1]))
	for s := 0; s+1 < len(points); s++ {
		x1, y := points[s][0], points[s][1]
		x2, y2 := points[s+1][0], points[s+1][1]
		if xs := jumps[s]; xs != nil {
			dir, sweep := -1.0, "0"
			if x2 > x1 {
				dir, sweep = 1, "1"
			}
			if dir == -1 {
				xs = slices.Clone(xs)
				slices.Reverse(xs)
			}
			for _, cx := range xs {
				fmt.Fprintf(&d, " L%s,%s A%s,%s 0 0 %s %s,%s", num(cx-dir*r), num(y), num(r), num(r), sweep, num(cx+dir*r), num(y))
			}
		}
		fmt.Fprintf(&d, " L%s,%s", num(x2), num(y2))
	}
	return d.String()
}
