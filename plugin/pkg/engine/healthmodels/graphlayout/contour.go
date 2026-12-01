package graphlayout

import (
	"math"
	"slices"
)

// measureContours sets, for each card that nests a group, how far the group reaches to each side in every row it has
// cards in (the group centered under the card, the cards' edges), so the room two neighbors need is what their groups
// take in the rows they share: sibling groups pack against each other's real outline, not against their widest row.
// It says whether any contour changed.
func (g *graph) measureContours() bool {
	type span struct{ lo, hi float64 }
	rows := map[string]map[int]span{}
	lo, hi := map[string]float64{}, map[string]float64{}
	for _, id := range g.ids() {
		for _, key := range g.groups.In(id) {
			if _, ok := g.byID[key]; !ok {
				continue
			}
			if _, ok := lo[key]; !ok {
				lo[key], hi[key] = g.x[id], g.x[id]
			}
			lo[key], hi[key] = math.Min(lo[key], g.x[id]), math.Max(hi[key], g.x[id])
		}
	}
	for _, id := range g.ids() {
		for _, key := range g.groups.In(id) {
			if _, ok := g.byID[key]; !ok {
				continue
			}
			if rows[key] == nil {
				rows[key] = map[int]span{}
			}
			center := (lo[key] + hi[key]) / 2
			d := g.depth[id]
			sp, ok := rows[key][d]
			if !ok {
				sp = span{math.Inf(1), math.Inf(-1)}
			}
			sp.lo, sp.hi = math.Min(sp.lo, g.x[id]-center-g.o.CardWidth/2), math.Max(sp.hi, g.x[id]-center+g.o.CardWidth/2)
			rows[key][d] = sp
		}
	}
	contour := make(map[string]map[int][2]float64, len(rows))
	changed := false
	for key, r := range rows {
		contour[key] = make(map[int][2]float64, len(r))
		for d, sp := range r {
			contour[key][d] = [2]float64{sp.lo, sp.hi}
			old, ok := g.contour[key][d]
			changed = changed || !ok || math.Abs(old[0]-sp.lo) > 0.5 || math.Abs(old[1]-sp.hi) > 0.5
		}
	}
	g.contour = contour
	return changed
}

// contourSep is the distance two neighbors of a row need so their groups, in every row both have cards in, keep a
// card gap and a GroupGap between them.
func (g *graph) contourSep(a, b string) float64 {
	need := 0.0
	ca, cb := g.contour[a], g.contour[b]
	for d, ra := range ca {
		if rb, ok := cb[d]; ok {
			need = math.Max(need, ra[1]-rb[0]+g.o.HGap+g.o.GroupGap)
		}
	}
	return need
}

// closeGaps moves the cards right of every empty band left, so the band is as wide as the room the groups facing each
// other across it need (the larger of HGap and two GroupGaps and, in each row, sep of the two cards that face it, less a
// card) and no wider. A band is a stretch of x that no card and no group's box reaches in any row, so
// no group is cut and no outline comes nearer than it had to; the cards of each side keep their places among themselves.
func (g *graph) closeGaps() {
	type span struct{ lo, hi float64 }
	half := g.o.CardWidth / 2
	var spans []span
	for _, layer := range g.layers {
		for _, id := range layer {
			spans = append(spans, span{g.x[id] - half, g.x[id] + half})
		}
	}
	lo, hi := map[string]float64{}, map[string]float64{}
	for _, id := range g.ids() {
		for _, key := range g.groups.In(id) {
			if _, ok := g.byID[key]; !ok {
				continue
			}
			if _, ok := lo[key]; !ok {
				lo[key], hi[key] = g.x[id], g.x[id]
			}
			lo[key], hi[key] = math.Min(lo[key], g.x[id]), math.Max(hi[key], g.x[id])
		}
	}
	for key := range lo {
		spans = append(spans, span{lo[key] - half, hi[key] + half})
	}
	slices.SortFunc(spans, func(a, b span) int { return sign(a.lo - b.lo) })
	floor := g.o.HGap + 2*g.o.GroupGap
	// bandRoom is the room the cards on both sides of a band at reach..to need: in each row the nearest card on either side.
	bandRoom := func(reach, to float64) float64 {
		room := floor
		for _, layer := range g.layers {
			left, right := "", ""
			for _, id := range layer {
				if g.x[id]+half <= reach+0.001 && (left == "" || g.x[id] > g.x[left]) {
					left = id
				}
				if g.x[id]-half >= to-0.001 && (right == "" || g.x[id] < g.x[right]) {
					right = id
				}
			}
			if left != "" && right != "" {
				room = math.Max(room, g.sep(left, right)-g.o.CardWidth)
			}
		}
		return room
	}
	type band struct{ from, shift float64 } // everything from x on moves left by shift
	var bands []band
	reach, shift := spans[0].hi, 0.0
	for _, sp := range spans[1:] {
		if gap := sp.lo - reach; gap > floor {
			room := bandRoom(reach, sp.lo)
			if gap > room {
				shift += gap - room
				bands = append(bands, band{sp.lo, shift})
			}
		}
		reach = math.Max(reach, sp.hi)
	}
	for id, x := range g.x {
		for _, b := range bands {
			if x-half >= b.from-0.001 {
				g.x[id] = x - b.shift
			}
		}
	}
}
