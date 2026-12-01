package graphlayout

import (
	"math"
	"slices"
)

// Nested entities are laid out as boxes: the cards of one nested group (the cards that share a parent key, with the
// groups inside them) stay together in every row, and the whole group moves as one unit to sit under the entity that
// nests it. The rows and their order come from the graph as for any other card; the two passes below make the group a unit.

// placeCards sets the x of every card. With nested groups the cards are placed again until the groups' widths settle:
// neighboring cards that nest groups leave the groups below them the room their contours need (contour.go), the groups
// stay under their entities, and the bands left empty between groups are closed.
func (g *graph) placeCards() {
	boxes := g.hasNested() && !g.o.ContextRows
	for pass := 0; ; pass++ {
		g.placeHorizontally()
		g.centerRoot()
		g.straighten()
		if boxes {
			g.placeGroups()
		}
		if !boxes || pass >= contourPasses || !g.measureContours() || g.ctx.Err() != nil {
			break
		}
	}
	if boxes {
		g.closeGaps()
		g.centerRoot() // closing the bands moved cards
	}
	g.placeContext()
}

// contourPasses bounds how often placeCards places the cards again.
const contourPasses = 3

// groupedOrder makes the cards of each group contiguous in a row, at every level of nesting: a group's cards stay in
// the order they had and the group takes the place of the mean of their positions, so no card of another group (or of
// the model) sits between them.
func (g *graph) groupedOrder(layers [][]string) [][]string {
	out := make([][]string, len(layers))
	for i, layer := range layers {
		out[i] = g.contiguous(layer, 0)
	}
	return out
}

func (g *graph) contiguous(ids []string, level int) []string {
	type item struct {
		ids []string
		pos float64
	}
	var items []item
	at := map[string]int{}
	for i, id := range ids {
		chain := g.groups.In(id)
		if len(chain) <= level {
			items = append(items, item{[]string{id}, float64(i)})
			continue
		}
		k, ok := at[chain[level]]
		if !ok {
			k = len(items)
			at[chain[level]] = k
			items = append(items, item{})
		}
		items[k].ids = append(items[k].ids, id)
		items[k].pos += float64(i)
	}
	slices.SortStableFunc(items, func(a, b item) int {
		return sign(a.pos/float64(len(a.ids)) - b.pos/float64(len(b.ids)))
	})
	var out []string
	for _, it := range items {
		if len(g.groups.In(it.ids[0])) > level {
			out = append(out, g.contiguous(it.ids, level+1)...)
		} else {
			out = append(out, it.ids...)
		}
	}
	return out
}

// placeGroups moves each nested group, outermost first, so its center is under the card that nests it, as far as the
// cards beside it in its rows allow (the room between cards, sep): the group never passes a card of its rows.
func (g *graph) placeGroups() {
	members := map[string][]string{}
	var keys []string
	for _, layer := range g.layers {
		for _, id := range layer {
			for _, key := range g.groups.In(id) {
				if _, ok := g.byID[key]; !ok {
					continue // the models above have no card that nests them
				}
				if _, ok := members[key]; !ok {
					keys = append(keys, key)
				}
				members[key] = append(members[key], id)
			}
		}
	}
	slices.SortStableFunc(keys, func(a, b string) int { return len(g.groups.In(a)) - len(g.groups.In(b)) })
	// A group next to another may have to wait for it to move first, so the passes repeat until nothing moves.
	for pass := 0; pass < groupPasses && g.ctx.Err() == nil; pass++ {
		moved := 0.0
		for _, key := range keys {
			moved = math.Max(moved, g.placeGroup(key, members[key]))
		}
		if moved < 0.5 {
			break
		}
	}
}

// groupPasses bounds the passes of placeGroups.
const groupPasses = 8

// placeGroup moves one group and says how far.
func (g *graph) placeGroup(opener string, ids []string) float64 {
	in := make(map[string]bool, len(ids))
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, id := range ids {
		in[id] = true
		lo, hi = math.Min(lo, g.x[id]), math.Max(hi, g.x[id])
	}
	shift := g.x[opener] - (lo+hi)/2
	minShift, maxShift := math.Inf(-1), math.Inf(1)
	for _, layer := range g.layers {
		first, last := -1, -1
		for i, id := range layer {
			if in[id] {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if first < 0 {
			continue
		}
		if first > 0 {
			n := layer[first-1]
			minShift = math.Max(minShift, g.x[n]+g.sep(n, layer[first])-g.x[layer[first]])
		}
		if last+1 < len(layer) {
			n := layer[last+1]
			maxShift = math.Min(maxShift, g.x[n]-g.sep(layer[last], n)-g.x[layer[last]])
		}
	}
	if minShift > maxShift { // no room either way
		return 0
	}
	shift = math.Min(math.Max(shift, minShift), maxShift)
	for _, id := range ids {
		g.x[id] += shift
	}
	return math.Abs(shift)
}

// hasNested says whether a group of nested entities is opened below an entity.
func (g *graph) hasNested() bool {
	for _, gr := range g.groups.List() {
		if gr.Kind == KindNested {
			return true
		}
	}
	return false
}

// ids are the cards, row by row.
func (g *graph) ids() []string {
	var out []string
	for _, layer := range g.layers {
		out = append(out, layer...)
	}
	return out
}

// centerRoot puts a single root in the middle of the whole graph, not over the mean of its children.
func (g *graph) centerRoot() {
	if len(g.layers[0]) != 1 || len(g.layers) < 2 {
		return
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range g.x {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	g.x[g.layers[0][0]] = (lo + hi) / 2
}
