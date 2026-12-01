package graphlayout

import (
	"math"
	"slices"
)

// plainClearance is how far a plain outline keeps from the outline of another group that is not inside it or round it.
const plainClearance = 8.0

// plainOutlines draws each outline as one plain rectangle, the box round its rectangles, unless that box would cross
// another outline (one inside another is fine), come within plainClearance of the outline of an unrelated group, reach
// out of the outline of the group it is in, or cut a card of another model: then it keeps the row shape. The outlines
// are taken outermost first, so a nested outline is judged against the final shape of the one it is in.
func plainOutlines(list []Outline, nodes []PositionedNode, o Options, gs Groups) []Outline {
	boxes := make([]Rect, len(list))
	members := make([]map[string]bool, len(list))
	for i, f := range list {
		if len(f.Rects) == 0 {
			continue
		}
		boxes[i] = boxOf(f.Rects)
		members[i] = map[string]bool{}
		for _, id := range f.Members {
			members[i][id] = true
		}
	}
	index := make(map[string]int, len(list))
	for i, f := range list {
		index[f.Key] = i
	}
	// inside says whether the group a is inside the group b (through the openers)
	inside := func(a, b string) bool {
		for cur, n := a, 0; cur != "" && n <= len(list); n++ {
			g, ok := gs.Group(cur)
			if !ok || g.Kind != KindNested {
				return false
			}
			if g.Parent == b && b != "" {
				return true
			}
			cur = g.Parent
		}
		return false
	}
	out := make([]Outline, len(list))
	copy(out, list)
	for i, f := range list {
		if len(f.Rects) == 0 {
			continue
		}
		box := boxes[i]
		plain := true
		for j, b := range boxes {
			if j == i || len(list[j].Rects) == 0 {
				continue
			}
			if meets(box, b) && !holds(box, b) && !holds(b, box) {
				plain = false
				break
			}
			if inside(f.Key, list[j].Key) {
				if !coveredBy(out[j].Rects, grown(box, 1)) {
					plain = false
					break
				}
			} else if !inside(list[j].Key, f.Key) && nearRects(box, out[j].Rects, plainClearance) {
				plain = false
				break
			}
		}
		for _, n := range nodes {
			if !plain {
				break
			}
			if members[i][n.ID] || !meets(box, Rect{n.X - o.CardWidth/2, n.Y - o.CardHeight/2, o.CardWidth, o.CardHeight}) {
				continue
			}
			// a card of a model inside this one (another outline's) is not cut by it
			inner := false
			for j := range list {
				if j != i && members[j][n.ID] && holds(box, boxes[j]) {
					inner = true
					break
				}
			}
			plain = inner
		}
		if plain {
			out[i].Rects = []Rect{box}
		}
	}
	return out
}

func grown(r Rect, d float64) Rect { return Rect{r.X - d, r.Y - d, r.Width + 2*d, r.Height + 2*d} }

// nearRects says whether the rectangle comes within d of any of the rectangles.
func nearRects(r Rect, rects []Rect, d float64) bool {
	for _, q := range rects {
		dx := math.Max(0, math.Max(r.X-(q.X+q.Width), q.X-(r.X+r.Width)))
		dy := math.Max(0, math.Max(r.Y-(q.Y+q.Height), q.Y-(r.Y+r.Height)))
		if math.Hypot(dx, dy) < d {
			return true
		}
	}
	return false
}

// coveredBy says whether the rectangles together cover r completely.
func coveredBy(rects []Rect, r Rect) bool {
	xs := []float64{r.X, r.X + r.Width}
	ys := []float64{r.Y, r.Y + r.Height}
	for _, q := range rects {
		xs = append(xs, q.X, q.X+q.Width)
		ys = append(ys, q.Y, q.Y+q.Height)
	}
	slices.Sort(xs)
	slices.Sort(ys)
	for i := 0; i+1 < len(xs); i++ {
		if xs[i+1]-xs[i] < 1e-6 {
			continue
		}
		mx := (xs[i] + xs[i+1]) / 2
		if mx <= r.X || mx >= r.X+r.Width {
			continue
		}
		for j := 0; j+1 < len(ys); j++ {
			if ys[j+1]-ys[j] < 1e-6 {
				continue
			}
			my := (ys[j] + ys[j+1]) / 2
			if my <= r.Y || my >= r.Y+r.Height {
				continue
			}
			if !slices.ContainsFunc(rects, func(q Rect) bool { return q.X < mx && mx < q.X+q.Width && q.Y < my && my < q.Y+q.Height }) {
				return false
			}
		}
	}
	return true
}
