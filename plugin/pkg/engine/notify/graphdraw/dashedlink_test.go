package graphdraw

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

func TestDashedLink(t *testing.T) {
	own := graph.GraphNode{}
	nested := graph.GraphNode{Model: "hm-chat"}
	folded := graph.GraphNode{Folds: "k"}
	cases := map[string]struct {
		target   string
		src, dst graph.GraphNode
		want     bool
	}{
		"same model":                       {"Healthy", own, own, false},
		"where the model changes":          {"Healthy", own, nested, true},
		"from a folded card inwards":       {"Healthy", folded, nested, false},
		"to a nesting entity of the model": {"Healthy", folded, graph.GraphNode{Model: "hm-chat", NestedModel: "m"}, false},
		"to an Unknown entity":             {"Unknown", folded, nested, true},
	}
	for name, c := range cases {
		if got := dashedLink(c.target, c.src, c.dst); got != c.want {
			t.Errorf("%s: dashed = %v, want %v", name, got, c.want)
		}
	}
}
