package graph

import "slices"

// AlignEntity makes the alerted entity's card say the state the alert says. The graph is read after the alert fired:
// the model's own read may not have caught up with the alert yet (or already reads recovered), and an image of the
// alert that shows its entity healthy is no image of it. Only a failing state (Degraded, Unhealthy) is put on a card
// that reads better, and only on the model's own entity, not on a card of a nested model that shares its name. The
// nodes are copied; every other state stays as read.
func AlignEntity(nodes []GraphNode, entity, state string) []GraphNode {
	if entity == "" || (state != "Degraded" && state != "Unhealthy") {
		return nodes
	}
	i := slices.IndexFunc(nodes, func(n GraphNode) bool { return n.ID == entity && n.ModelID == "" })
	if i < 0 || nodes[i].State == state || nodes[i].State == "Unhealthy" {
		return nodes
	}
	out := slices.Clone(nodes)
	out[i].State = state
	return out
}
