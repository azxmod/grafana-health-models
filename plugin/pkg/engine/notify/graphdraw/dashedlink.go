package graphdraw

import "github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"

// dashedLink is whether a link is dashed: to an Unknown entity, or where the model changes along it (a nesting entity to
// the root of the model it nests). A link inside one model is solid, also to an entity that nests a model, and so is a
// link from a folded card (a nesting entity with the nested model's root in it) to the nested model's entities.
func dashedLink(target string, src, dst graph.GraphNode) bool {
	return target == "Unknown" || (src.Folds == "" && src.Model != dst.Model)
}
