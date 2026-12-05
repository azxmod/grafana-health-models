package graphlayout

import "strings"

// withPathOrigins gives options the origins of graphs the fixtures write as keys ("a|x" is x in the model the card a
// opened, "a|b|x" is in the model the card a|b of that model opened, "~up|m|x" is x of the model above m): the test's way
// to say where its cards come from, the one place a key is read. The layout itself reads only the origins.
func withPathOrigins(o Options, nodes []Node) Options {
	seen := map[string]bool{}
	add := func(id, kind, parent string) {
		if !seen[id] {
			seen[id] = true
			o.Origins = append(o.Origins, Origin{ID: id, Kind: kind, Parent: parent})
		}
	}
	for _, n := range nodes {
		if cut := strings.LastIndex(n.ID, "|"); strings.HasPrefix(n.ID, "~up|") {
			add(n.ID, KindParent, n.ID[:cut])
		} else if cut > 0 {
			add(n.ID, KindNested, n.ID[:cut])
			// the card that opened its model is nested too when its key says so
			for p := n.ID[:cut]; strings.Contains(p, "|"); p = p[:strings.LastIndex(p, "|")] {
				add(p, KindNested, p[:strings.LastIndex(p, "|")])
			}
		}
	}
	return o
}
