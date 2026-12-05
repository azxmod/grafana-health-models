package graphlayout

import "slices"

// The kinds of a card, as the graph query's nodes frame says (datasource/graph KindOwn, KindNested, KindParent).
const (
	KindOwn    = "own"
	KindNested = "nested"
	KindParent = "parent"
)

// Origin is where a card comes from: an entity of the model itself, of a nested model opened below one of its entities
// (Parent is the ID of the card that opened the model), or of a model above (Parent is the key the models above share).
type Origin struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Parent string `json:"parentKey"`
}

// isOwn: an entity of the model itself (a card with no origin is one too).
func (o Origin) isOwn() bool { return o.Kind == "" || o.Kind == KindOwn }

// Rect is one rectangle of an outline: the cards of one row of a model, or the gap between two rows.
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Outline is the line round the cards of one group: its Polygon, the union of its rectangles as one closed polygon. Key
// is the key of its Group (the Parent its cards share); "" is the model's own outline. The reply's Groups say who is in
// it; Rects and Members stay on the server.
type Outline struct {
	Key string `json:"key"`
	// Polygon is the corners of the outline, clockwise on screen, snapped to 0.5 (Polygon of Rects): what the panel and
	// the image draw, both with a rounded corner (CornerRadius).
	Polygon []Point  `json:"polygon"`
	Rects   []Rect   `json:"-"`
	Members []string `json:"-"`
}

// CornerRadius is the radius of the corners of an outline, in graph units, in the panel and in the image (less where a
// side is short: the corner takes at most half of each side).
const CornerRadius = 10.0

const (
	// minBridge is the least two rows of an outline overlap in x for the gap between them to be that overlap; bridgeReach
	// is how far into each row the bridge between two rows that overlap less reaches (a corner radius twice)
	minBridge     = 4.0
	bridgeReach   = 2 * CornerRadius
	outlinePad    = 16.0
	outlineOwnPad = 24.0 // wider at the sides: a link that drops through the model, beside its outermost cards, runs midway to the outline
	// each outline inside another one grows the outer one by this much, so the outlines nest visibly
	outlineNestPad = 8.0
)

// Outlines are the outlines of a laid out graph, outermost first: the model's own when own is set (the model page: the
// cards that are not another model's), then one for each model a card says it is in (Origin.Parent: the cards that
// share it), inside the outline of the card that opened it. Each is one plain rectangle, unless that would cross another
// outline, come within plainClearance of an unrelated one, reach out of the outline of the group it is in or cut a card
// of another model: then it keeps the row shape that follows its cards (outlinefit.go). Only the origins say what
// a card is in; an ID is never read.
func Outlines(l Layout, origins []Origin, o Options, own bool) []Outline {
	if len(origins) == 0 {
		return nil
	}
	at := make(map[string]PositionedNode, len(l.Nodes))
	ids := make([]string, len(l.Nodes))
	for i, n := range l.Nodes {
		at[n.ID] = n
		ids[i] = n.ID
	}
	var list []Outline
	for _, g := range NewGroups(origins, ids).List() {
		if g.Kind == KindOwn {
			if own {
				list = append(list, Outline{Key: g.Key, Rects: rowRects(placed(at, g.Members), o, outlinePad, outlineOwnPad), Members: g.Members})
			}
			continue
		}
		pad := outlinePad + outlineNestPad*float64(g.below)
		list = append(list, Outline{Key: g.Key, Rects: rowRects(placed(at, g.Members), o, pad, pad), Members: g.Members})
	}
	list = plainOutlines(list, l.Nodes, o, NewGroups(origins, ids))
	for i := range list {
		list[i].Polygon = Polygon(list[i].Rects)
	}
	return list
}

func placed(at map[string]PositionedNode, ids []string) []PositionedNode {
	out := make([]PositionedNode, 0, len(ids))
	for _, id := range ids {
		out = append(out, at[id])
	}
	return out
}

// rowRects are the rectangles that together cover the cards, padded: one round the cards of each row and one over the gap
// between two rows next to each other, so the outline follows the model's shape and never reaches over the cards of
// another model in other rows (the layout keeps the outlines of one row apart, GroupGap). Cards are centered at X, Y.
func rowRects(cards []PositionedNode, o Options, pad, padX float64) []Rect {
	byRow := map[float64][]PositionedNode{}
	var ys []float64
	for _, n := range cards {
		if _, ok := byRow[n.Y]; !ok {
			ys = append(ys, n.Y)
		}
		byRow[n.Y] = append(byRow[n.Y], n)
	}
	slices.Sort(ys)
	extent := func(row []PositionedNode) (lo, hi float64) {
		lo, hi = row[0].X-o.CardWidth/2, row[0].X+o.CardWidth/2
		for _, n := range row[1:] {
			lo, hi = min(lo, n.X-o.CardWidth/2), max(hi, n.X+o.CardWidth/2)
		}
		return lo - padX, hi + padX
	}
	var rects []Rect
	for i, y := range ys {
		x0, x1 := extent(byRow[y])
		rects = append(rects, Rect{x0, y - o.CardHeight/2 - pad, x1 - x0, o.CardHeight + 2*pad})
		if i+1 == len(ys) {
			continue
		}
		nx0, nx1 := extent(byRow[ys[i+1]])
		top, bottom := y+o.CardHeight/2+pad, ys[i+1]-o.CardHeight/2-pad
		lo, hi := max(x0, nx0), min(x1, nx1)
		if bottom <= top { // the rows' bands overlap: only rows that meet in less than a bridge need one, in the overlap
			if hi-lo >= minBridge {
				continue
			}
			top, bottom = bottom, top
			if bottom <= top {
				bottom = top + outlineSnap
			}
		}
		// Where the two rows overlap in x. With no overlap, or one narrower than minBridge (a sliver would split the union
		// in two), a bridge from each row's facing edge, reaching bridgeReach into both rows: one piece, no wider than that.
		if hi-lo < minBridge {
			p0, p1, q0, q1 := x0, x1, nx0, nx1
			if nx0 < x0 || (nx0 == x0 && nx1 < x1) {
				p0, p1, q0, q1 = nx0, nx1, x0, x1
			}
			lo, hi = max(p1-bridgeReach, p0), min(q0+bridgeReach, q1)
			if hi <= lo {
				lo, hi = min(x0, nx0), max(x1, nx1)
			}
		}
		rects = append(rects, Rect{lo, top, hi - lo, bottom - top})
	}
	return rects
}

func boxOf(rects []Rect) Rect {
	x0, y0 := rects[0].X, rects[0].Y
	x1, y1 := x0+rects[0].Width, y0+rects[0].Height
	for _, r := range rects[1:] {
		x0, y0 = min(x0, r.X), min(y0, r.Y)
		x1, y1 = max(x1, r.X+r.Width), max(y1, r.Y+r.Height)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

func meets(a, b Rect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func holds(a, b Rect) bool {
	return a.X <= b.X && a.Y <= b.Y && a.X+a.Width >= b.X+b.Width && a.Y+a.Height >= b.Y+b.Height
}
