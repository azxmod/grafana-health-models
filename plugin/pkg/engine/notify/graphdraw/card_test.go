package graphdraw

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

func TestSharedMarkNamesTheFullCopyAndTheClosedCards(t *testing.T) {
	for _, c := range []struct {
		n    graph.GraphNode
		want string
	}{
		{graph.GraphNode{SharedBy: "b\nc"}, "Shared"},
		{graph.GraphNode{SharedWith: "a"}, "Nested"},
		{graph.GraphNode{}, ""},
	} {
		if got := sharedMark(c.n); got != c.want {
			t.Errorf("sharedMark(%+v) = %q, want %q", c.n, got, c.want)
		}
	}
}
