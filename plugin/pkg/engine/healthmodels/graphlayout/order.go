package graphlayout

import (
	"context"
	"math"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// titles compares like String.prototype.localeCompare does in the panel (the root collation).
var titles = collate.New(language.Und)

// countCrossings is the number of links between adjacent layers that cross, for the order the layers are in.
func countCrossings(layers [][]string, up, peers map[string][]string) float64 {
	total := 0.0
	for _, layer := range layers { // a link along a row with cards between its ends costs one for each of them
		pos := map[string]int{}
		for i, id := range layer {
			pos[id] = i
		}
		for _, id := range layer {
			for _, p := range peers[id] {
				total += math.Max(0, float64(abs(pos[p]-pos[id])-1)) / 2
			}
		}
	}
	for l := 1; l < len(layers); l++ {
		pos := map[string]int{}
		for i, id := range layers[l-1] {
			pos[id] = i
		}
		var links [][2]int
		for i, id := range layers[l] {
			for _, p := range up[id] {
				links = append(links, [2]int{pos[p], i})
			}
		}
		for a := range links {
			for b := a + 1; b < len(links); b++ {
				if (links[a][0]-links[b][0])*(links[a][1]-links[b][1]) < 0 {
					total++
				}
			}
		}
	}
	return total
}

// orderLayers is the barycenter crossing reduction: alternate downward (by parents) and upward (by children) sweeps;
// the orders with the fewest crossings of all the sweeps are returned, the best first. It sorts layers in place.
func orderLayers(ctx context.Context, layers [][]string, up, down, peers map[string][]string, title func(string) string, sweeps int) [][][]string {
	pos := map[string]int{}
	index := func(layer []string) {
		for i, id := range layer {
			pos[id] = i
		}
	}
	sortBy := func(layer []string, neighbours map[string][]string) {
		key := make(map[string]float64, len(layer))
		for _, id := range layer {
			ns := slices.Concat(neighbours[id], peers[id])
			if len(ns) == 0 {
				key[id] = float64(pos[id])
				continue
			}
			s := 0.0
			for _, n := range ns {
				s += float64(pos[n])
			}
			key[id] = s / float64(len(ns))
		}
		slices.SortStableFunc(layer, func(a, b string) int {
			if d := sign(key[a] - key[b]); d != 0 {
				return d
			}
			return pos[a] - pos[b]
		})
		index(layer)
	}
	byTitle := func(layer []string) {
		slices.SortStableFunc(layer, func(a, b string) int { return titles.CompareString(title(a), title(b)) })
		index(layer)
	}

	byTitle(layers[0])
	for l := 1; l < len(layers); l++ {
		byTitle(layers[l])
		sortBy(layers[l], up)
	}
	var keys []string
	seen := map[string][][]string{}
	keep := func() {
		var b strings.Builder
		cp := make([][]string, len(layers))
		for i, layer := range layers {
			cp[i] = slices.Clone(layer)
			b.WriteString(strings.Join(layer, "\x00") + "\x01")
		}
		if _, ok := seen[b.String()]; !ok {
			keys = append(keys, b.String())
		}
		seen[b.String()] = cp
	}
	keep()
	for sweep := 0; sweep < sweeps && ctx.Err() == nil; sweep++ {
		for l := len(layers) - 2; l >= 0; l-- {
			sortBy(layers[l], down)
		}
		for l := 1; l < len(layers); l++ {
			sortBy(layers[l], up)
		}
		keep()
	}
	if ctx.Err() != nil {
		return [][][]string{layers}
	}
	orders := make([][][]string, len(keys))
	cross := make([]float64, len(keys))
	idx := make([]int, len(keys))
	for i, k := range keys {
		orders[i], cross[i], idx[i] = seen[k], countCrossings(seen[k], up, peers), i
	}
	slices.SortStableFunc(idx, func(a, b int) int { return sign(cross[a] - cross[b]) })
	var out [][][]string
	for _, i := range idx[:min(maxOrders, len(idx))] {
		out = append(out, orders[i])
	}
	return out
}
