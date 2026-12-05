package graph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The limits of an entity's image (EntityView), fixed so the image stays legible at the width a Teams card or an email
// shows it: a card is 180 of the image's 2000 px.
const (
	// MaxAncestorRows is how many rows of the model's own ancestors are drawn above the entity; the entities of other
	// models that depend on it are one more row above them
	MaxAncestorRows = 3
	// MaxRowCards is the most cards in a row above, the folded "and N more" card included
	MaxRowCards = 5
	// MaxFailingEnds is how many failing ends below the entity are drawn, the worst first
	MaxFailingEnds = 4
)

// foldedParentKey is the key of the folded card of the models above: it belongs to no one model.
const foldedParentKey = ParentPrefix + "more"

// ParentPrefix starts the IDs of the cards of the models above (the datasource's graph.ParentPrefix).
const ParentPrefix = "~up|"

// KindOwn, KindNested and KindParent are the kinds of a card (the nodes frame's kind).
const (
	KindOwn    = "own"
	KindNested = "nested"
	KindParent = "parent"
)

// EntityView cuts an expanded graph (ReadImage's: the nested models opened along the failing path, the entities of other
// models that depend on the entity as cards of kind parent) down to what the image of an alert on entity shows, when
// entity is not a commitment: the entity in the middle, below it only the failing path down to the failing ends (at
// most MaxFailingEnds), above it only its chain of ancestors to the root of its model (the MaxAncestorRows nearest
// rows) and, on top, the entities of other models that depend on it. A row above of more than MaxRowCards cards keeps
// the commitments first, then the worst states, and folds the rest into one "and N more" card. The graph of a
// commitment, of the model's root (its image is the whole model, as a commitment's) or of an entity the graph doesn't
// have, is returned as it is (cut false).
func EntityView(nodes []GraphNode, edges []GraphEdge, entity string) (viewNodes []GraphNode, viewEdges []GraphEdge, cut bool) {
	byID := make(map[string]GraphNode, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	focus, ok := byID[entity]
	if !ok || focus.Commitment || focus.ModelID != "" || focus.Kind == KindParent || entity == ownRoot(nodes, edges) {
		return nodes, edges, false
	}
	down, up := map[string][]string{}, map[string][]string{}
	for _, e := range edges {
		down[e.Source] = append(down[e.Source], e.Target)
		up[e.Target] = append(up[e.Target], e.Source)
	}
	keep := map[string]bool{entity: true}
	cutBelow(byID, down, up, entity, keep)

	// Above: the ancestors in the model itself by their distance to the entity, and the cards of the models above
	level := map[string]int{entity: 0}
	order := []string{entity}
	var referrers []string
	for i := 0; i < len(order); i++ {
		for _, p := range up[order[i]] {
			if _, seen := level[p]; seen {
				continue
			}
			level[p] = level[order[i]] + 1
			if byID[p].Kind == KindParent {
				referrers = append(referrers, p)
				continue
			}
			order = append(order, p)
		}
	}
	rep := map[string]string{} // the folded card that stands for a card
	var folded []GraphNode
	top := []string{entity} // the highest row of the model's own cards
	for l := 1; l <= MaxAncestorRows; l++ {
		var ids []string
		for _, id := range order[1:] {
			if level[id] == l {
				ids = append(ids, id)
				keep[id] = true
			}
		}
		if len(ids) > 0 {
			top = foldRow(byID, ids, fmt.Sprintf("~more|%d", l), "", KindOwn, rep, &folded)
		}
	}
	for _, id := range referrers {
		keep[id] = true
	}
	foldRow(byID, referrers, foldedParentKey, foldedParentKey, KindParent, rep, &folded)

	standing := func(id string) (string, bool) {
		if r, ok := rep[id]; ok {
			return r, true
		}
		return id, keep[id]
	}
	var outNodes []GraphNode
	for _, n := range nodes {
		if _, isFolded := rep[n.ID]; keep[n.ID] && !isFolded {
			outNodes = append(outNodes, n)
		}
	}
	outNodes = append(outNodes, folded...)
	seen := map[GraphEdge]bool{}
	var outEdges []GraphEdge
	add := func(s, t string) {
		if e := (GraphEdge{Source: s, Target: t}); s != t && !seen[e] {
			seen[e] = true
			outEdges = append(outEdges, e)
		}
	}
	for _, e := range edges {
		s, sok := standing(e.Source)
		t, tok := standing(e.Target)
		switch {
		case sok && tok:
			add(s, t)
		case sok && byID[e.Source].Kind == KindParent:
			// the root it nests is above the rows kept: it hangs from the highest row kept
			for _, id := range top {
				add(s, id)
			}
		}
	}
	return outNodes, outEdges, true
}

// foldRow keeps the ids' cards up to MaxRowCards: the commitments first, then the worst states, then the titles; with
// more, the last place is a folded card "and N more" (id, kind, parentKey) in the worst state of the folded ones,
// which stands (rep) for each of them. It returns the row's cards, the folded one included.
func foldRow(byID map[string]GraphNode, ids []string, id, parentKey, kind string, rep map[string]string, folded *[]GraphNode) []string {
	if len(ids) <= MaxRowCards {
		return ids
	}
	sorted := slices.Clone(ids)
	slices.SortStableFunc(sorted, func(a, b string) int {
		na, nb := byID[a], byID[b]
		return cmp.Or(cmp.Compare(flag(nb.Commitment), flag(na.Commitment)), cmp.Compare(severity(nb.State), severity(na.State)),
			strings.Compare(strings.ToLower(cmp.Or(na.Title, a)), strings.ToLower(cmp.Or(nb.Title, b))))
	})
	rest := sorted[MaxRowCards-1:]
	unhealthy, degraded := 0, 0
	for _, r := range rest {
		switch byID[r].State {
		case "Unhealthy":
			unhealthy++
		case "Degraded":
			degraded++
		}
		rep[r] = id
	}
	title := fmt.Sprintf("and %d more", len(rest))
	if unhealthy > 0 {
		title += fmt.Sprintf(", %d unhealthy", unhealthy)
	}
	if degraded > 0 {
		title += fmt.Sprintf(", %d degraded", degraded)
	}
	*folded = append(*folded, GraphNode{ID: id, Title: title, State: "Unknown", Kind: kind, ParentKey: parentKey, Folded: true})
	return append(slices.Clone(sorted[:MaxRowCards-1]), id)
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// severity orders the states for what is shown first: Unhealthy, Degraded, Unknown, Healthy.
func severity(state string) int {
	return map[string]int{"Unhealthy": 3, "Degraded": 2, "Unknown": 1}[state]
}

// cutBelow keeps the failing path below the entity: the failing ends (at most MaxFailingEnds, the worst and deepest
// first), the entities between them and the entity, and the "+N more" cards of failing nested models that were not
// opened and hang from them.
func cutBelow(byID map[string]GraphNode, down, up map[string][]string, entity string, keep map[string]bool) {
	depth := map[string]int{entity: 0}
	order := []string{entity}
	for i := 0; i < len(order); i++ {
		for _, c := range down[order[i]] {
			if _, ok := depth[c]; !ok {
				depth[c] = depth[order[i]] + 1
				order = append(order, c)
			}
		}
	}
	failing := func(id string) bool { s := byID[id].State; return s == "Degraded" || s == "Unhealthy" }
	var ends []string
	for _, id := range order[1:] {
		if failing(id) && !slices.ContainsFunc(down[id], func(c string) bool { _, below := depth[c]; return below && failing(c) }) {
			ends = append(ends, id)
		}
	}
	slices.SortStableFunc(ends, func(a, b string) int {
		return cmp.Or(cmp.Compare(severity(byID[b].State), severity(byID[a].State)), cmp.Compare(depth[b], depth[a]))
	})
	if len(ends) > MaxFailingEnds {
		ends = ends[:MaxFailingEnds]
	}
	var walk func(id string)
	walk = func(id string) {
		if keep[id] {
			return
		}
		keep[id] = true
		for _, p := range up[id] {
			if _, below := depth[p]; below {
				walk(p)
			}
		}
	}
	for _, id := range ends {
		walk(id)
	}
	for _, id := range order[1:] {
		if n := byID[id]; n.Kind == KindNested && n.Name == "" && slices.ContainsFunc(up[id], func(p string) bool { return keep[p] }) {
			keep[id] = true
		}
	}
}

// ownRoot is the root of the model itself: the first of its own cards that no other own card points to ("" for a
// model that is one cycle).
func ownRoot(nodes []GraphNode, edges []GraphEdge) string {
	own := map[string]bool{}
	for _, n := range nodes {
		if n.ModelID == "" && n.Kind != KindParent {
			own[n.ID] = true
		}
	}
	child := map[string]bool{}
	for _, e := range edges {
		if own[e.Source] {
			child[e.Target] = true
		}
	}
	for _, n := range nodes {
		if own[n.ID] && !child[n.ID] {
			return n.ID
		}
	}
	return ""
}
