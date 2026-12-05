package graphlayout

import (
	"context"
	"math"
	"slices"
	"strings"
)

// placeHorizontally packs each layer, then pulls cards towards the median x of their parents (the mean of their
// children going up), keeping the order and the minimum spacing.
func (g *graph) placeHorizontally() {
	x := map[string]float64{}
	g.x = x
	cw := g.o.CardWidth
	for _, layer := range g.layers {
		cursor := 0.0
		for i, id := range layer {
			if i == 0 {
				cursor += cw/2 + g.o.GroupGap*float64(g.groups.Levels(id))
			} else {
				cursor += g.sep(layer[i-1], id)
			}
			x[id] = cursor
		}
	}
	extent := func(layer []string) float64 {
		if len(layer) == 0 {
			return 0
		}
		return x[layer[len(layer)-1]] + cw/2
	}
	widest := 0.0
	for _, layer := range g.layers {
		widest = math.Max(widest, extent(layer))
	}
	for _, layer := range g.layers {
		w := extent(layer)
		for _, id := range layer {
			x[id] += (widest - w) / 2
		}
	}
	align := func(layer []string, neighbours map[string][]string, byMedian bool) {
		if len(layer) == 0 {
			return
		}
		desired := make([]float64, len(layer))
		for i, id := range layer {
			ns := neighbours[id]
			if len(ns) == 0 {
				desired[i] = x[id]
				continue
			}
			vs := make([]float64, len(ns))
			for k, n := range ns {
				vs[k] = x[n]
			}
			if byMedian {
				desired[i] = median(vs)
			} else {
				desired[i] = mean(vs)
			}
		}
		g.settle(layer, desired)
	}
	for sweep := 0; sweep < alignSweeps; sweep++ {
		for l := 1; l < len(g.layers); l++ {
			align(g.layers[l], g.up, true)
		}
		for l := len(g.layers) - 2; l >= 0; l-- {
			align(g.layers[l], g.down, false)
		}
	}
	g.x = x
}

// settle moves a row to the desired x's as far as the minimum spacing allows, the row as a whole as near as it can.
func (g *graph) settle(layer []string, desired []float64) {
	xs := slices.Clone(desired)
	for i := 1; i < len(xs); i++ {
		xs[i] = math.Max(xs[i], xs[i-1]+g.sep(layer[i-1], layer[i]))
	}
	for i := len(xs) - 2; i >= 0; i-- {
		xs[i] = math.Min(xs[i], xs[i+1]-g.sep(layer[i], layer[i+1]))
	}
	sum := 0.0
	for i, d := range desired {
		sum += d - xs[i]
	}
	shift := sum / float64(len(xs))
	for i, id := range layer {
		g.x[id] = xs[i] + shift
	}
}

func mean(v []float64) float64 {
	s := 0.0
	for _, n := range v {
		s += n
	}
	return s / float64(len(v))
}

// median is the middle value; of an even count, the mean of the middle two.
func median(v []float64) float64 {
	sorted := slices.Clone(v)
	slices.Sort(sorted)
	mid := len(sorted) >> 1
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// lane is a horizontal lane in a gap: the x of everything on it, and of the verticals that reach it from above or below.
type lane struct {
	key string
	xs  []float64
	// drops are the verticals from the top of the gap down to the lane, entries those from the lane down to the bottom
	drops, entries []float64
}

func minMax(v []float64) (float64, float64) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, n := range v {
		lo, hi = math.Min(lo, n), math.Max(hi, n)
	}
	return lo, hi
}

// laneCrossings is the verticals that cross another lane, for lanes in this order top to bottom.
func laneCrossings(order []*lane) int {
	total := 0
	for i, l := range order {
		for j, other := range order {
			if i == j {
				continue
			}
			lo, hi := minMax(other.xs)
			verticals := l.entries
			if j < i { // a drop crosses the lanes above its own lane, an entry the lanes below it
				verticals = l.drops
			}
			for _, vx := range verticals {
				if vx > lo && vx < hi {
					total++
				}
			}
		}
	}
	return total
}

// orderLanes swaps neighboring lanes while that removes a crossing. A lane of a link from the models above (fin) stays
// above the buses: such a link has no stub below a bus.
func orderLanes(ctx context.Context, order []*lane) {
	fewest := laneCrossings(order)
	for improved := true; improved && fewest > 0 && ctx.Err() == nil; {
		improved = false
		for i := 0; i+1 < len(order); i++ {
			if strings.HasPrefix(order[i].key, "fin:") && strings.HasPrefix(order[i+1].key, "bus:") {
				continue
			}
			order[i], order[i+1] = order[i+1], order[i]
			if c := laneCrossings(order); c < fewest {
				fewest, improved = c, true
			} else {
				order[i], order[i+1] = order[i+1], order[i]
			}
		}
	}
}

// simplify drops zero-length segments and merges collinear points.
func simplify(points []Point) []Point {
	var out []Point
	for _, p := range points {
		if n := len(out); n > 0 && out[n-1] == p {
			continue
		}
		if n := len(out); n > 1 {
			prev, last := out[n-2], out[n-1]
			if (prev[0] == last[0] && last[0] == p[0]) || (prev[1] == last[1] && last[1] == p[1]) {
				out[n-1] = p
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// afterColon is a lane key without its prefix ("out:", "in:"): what follows the first colon, whatever the IDs hold.
func afterColon(key string) string {
	_, rest, _ := strings.Cut(key, ":")
	return rest
}

// beforeBar is the ID of a lane (afterColon of its key) without its kind, which follows the last bar: an ID may hold bars.
func beforeBar(key string) string {
	if i := strings.LastIndex(key, "|"); i >= 0 {
		return key[:i]
	}
	return key
}

func cmpKeys(a, b string) int {
	if a < b {
		return 1
	}
	return -1
}

// straighten puts a child that is its parent's only child, and has no other parent, centered under it, so the link is
// one vertical line. A card in the way keeps it at the nearest free x: between its neighbors, which stay where they
// are. The rows go top to bottom, so a chain of such children runs straight down.
func (g *graph) straighten() {
	for _, layer := range g.layers {
		for i, id := range layer {
			parents := g.up[id]
			if len(parents) != 1 || len(g.down[parents[0]]) != 1 {
				continue
			}
			lo, hi := math.Inf(-1), math.Inf(1)
			if i > 0 {
				lo = g.x[layer[i-1]] + g.sep(layer[i-1], id)
			}
			if i+1 < len(layer) {
				hi = g.x[layer[i+1]] - g.sep(id, layer[i+1])
			}
			if lo > hi {
				continue
			}
			g.x[id] = math.Min(math.Max(g.x[parents[0]], lo), hi)
		}
	}
}
