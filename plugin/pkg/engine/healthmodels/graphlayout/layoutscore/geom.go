package layoutscore

import (
	"context"
	"math"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

var bg = context.Background()

const eps = 1e-6

// rect is a rectangle by its corners.
type rect struct{ x0, y0, x1, y1 float64 }

func (r rect) w() float64 { return r.x1 - r.x0 }
func (r rect) h() float64 { return r.y1 - r.y0 }

// meets is whether two rectangles share area.
func meets(a, b rect) bool {
	return a.x0 < b.x1-eps && b.x0 < a.x1-eps && a.y0 < b.y1-eps && b.y0 < a.y1-eps
}

func (r rect) grow(d float64) rect { return rect{r.x0 - d, r.y0 - d, r.x1 + d, r.y1 + d} }

func fromOutline(r graphlayout.Rect) rect { return rect{r.X, r.Y, r.X + r.Width, r.Y + r.Height} }

// distance is the gap between two rectangles (0 when they touch or overlap).
func distance(a, b rect) float64 {
	dx := math.Max(0, math.Max(a.x0-b.x1, b.x0-a.x1))
	dy := math.Max(0, math.Max(a.y0-b.y1, b.y0-a.y1))
	return math.Hypot(dx, dy)
}

// seg is a stretch of a link.
type seg struct {
	link           int
	x0, y0, x1, y1 float64
}

func (s seg) horizontal() bool { return math.Abs(s.y0-s.y1) < eps && math.Abs(s.x0-s.x1) >= eps }
func (s seg) vertical() bool   { return math.Abs(s.x0-s.x1) < eps && math.Abs(s.y0-s.y1) >= eps }
func (s seg) box() rect {
	return rect{math.Min(s.x0, s.x1), math.Min(s.y0, s.y1), math.Max(s.x0, s.x1), math.Max(s.y0, s.y1)}
}
func (s seg) length() float64 { return math.Abs(s.x1-s.x0) + math.Abs(s.y1-s.y0) }

// segsOf are the non-empty stretches of the links' polylines.
func segsOf(edges []graphlayout.RoutedEdge) []seg {
	var out []seg
	for i, e := range edges {
		for k := 0; k+1 < len(e.Points); k++ {
			s := seg{i, e.Points[k][0], e.Points[k][1], e.Points[k+1][0], e.Points[k+1][1]}
			if s.length() >= eps {
				out = append(out, s)
			}
		}
	}
	return out
}

// overlap is how far two intervals share.
func overlap(a0, a1, b0, b1 float64) float64 {
	return math.Min(math.Max(a0, a1), math.Max(b0, b1)) - math.Max(math.Min(a0, a1), math.Min(b0, b1))
}

// along: the position of a stretch across its direction and its extent along it.
func (s seg) across() float64 {
	if s.horizontal() {
		return s.y0
	}
	return s.x0
}

func (s seg) extent() (float64, float64) {
	if s.horizontal() {
		return math.Min(s.x0, s.x1), math.Max(s.x0, s.x1)
	}
	return math.Min(s.y0, s.y1), math.Max(s.y0, s.y1)
}

// cardRect is a card's box.
func cardRect(n graphlayout.PositionedNode, o graphlayout.Options) rect {
	return rect{n.X - o.CardWidth/2, n.Y - o.CardHeight/2, n.X + o.CardWidth/2, n.Y + o.CardHeight/2}
}
