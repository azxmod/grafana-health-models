package graphlayout

import "slices"

// contextAnchors are the entities of the model that nest the context row's cards: a card of a nested model (with
// ContextRows) to the card of the model itself that opened it, however deep the nesting goes.
func (g *graph) contextAnchors() map[string]string {
	if !g.o.ContextRows {
		return nil
	}
	anchors := map[string]string{}
	for _, o := range g.o.Origins {
		if a, ok := g.groups.Anchor(o.ID); ok {
			if _, ok := g.byID[a]; ok {
				anchors[o.ID] = a
			}
		}
	}
	return anchors
}

// placeContext puts the cards of the nested models, the last row with ContextRows, under the entity that nests them:
// the cards of one entity's models are centered on it, in the order of the entities, spread only as far as the frames
// of neighboring models need (g.settle), so the link from the entity drops straight down.
func (g *graph) placeContext() {
	anchors := g.contextAnchors()
	if len(anchors) == 0 {
		return
	}
	last := len(g.layers) - 1
	row := g.layers[last]
	if len(row) == 0 || slices.ContainsFunc(row, func(id string) bool { _, ok := anchors[id]; return !ok }) {
		return
	}
	slices.SortStableFunc(row, func(a, b string) int {
		if d := g.x[anchors[a]] - g.x[anchors[b]]; d != 0 {
			if d < 0 {
				return -1
			}
			return 1
		}
		return slices.Index(g.layers[g.depth[anchors[a]]], anchors[a]) - slices.Index(g.layers[g.depth[anchors[b]]], anchors[b])
	})
	desired := make([]float64, len(row))
	for start := 0; start < len(row); {
		end := start + 1
		for end < len(row) && anchors[row[end]] == anchors[row[start]] {
			end++
		}
		offset := make([]float64, end-start)
		for i := start + 1; i < end; i++ {
			offset[i-start] = offset[i-start-1] + g.sep(row[i-1], row[i])
		}
		for i := start; i < end; i++ {
			desired[i] = g.x[anchors[row[start]]] + offset[i-start] - offset[len(offset)-1]/2
		}
		start = end
	}
	g.settle(row, desired)
}
