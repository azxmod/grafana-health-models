package images

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graphdraw"
)

// shopGraph answers the graph of a model: a root, a commitment (Checkout) with the failing Orders and Cache below it, a
// healthy Queue under Orders, and the entity Search that is not a commitment.
type shopGraph struct{}

func (shopGraph) QueryFramesBetween(context.Context, map[string]any, string, string) ([]frames.Frame, error) {
	return []frames.Frame{
		{Name: "nodes", Cols: map[string][]any{
			"id":         {"root", "checkout", "orders", "queue", "cache", "search"},
			"title":      {"Shop", "Checkout", "Orders", "Queue", "Cache", "Search"},
			"state":      {"Unhealthy", "Unhealthy", "Unhealthy", "Healthy", "Unhealthy", "Healthy"},
			"commitment": {false, true, false, false, false, true},
			"kind":       {"own", "own", "own", "own", "own", "own"},
		}},
		{Name: "edges", Cols: map[string][]any{
			"source": {"root", "root", "checkout", "orders", "checkout"},
			"target": {"checkout", "search", "orders", "queue", "cache"},
		}},
	}, nil
}

func alert(entity string) card.Payload {
	return card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"model_id": "/m", "model": "shop", "entity": entity, "state": "Unhealthy"}}}}
}

// A commitment's image is the whole graph, drawn without the entity's view, and its cause is read from the graph as it
// came; the image of an entity that is not a commitment is the cut view with the ring.
func TestCommitmentIsDrawnWithoutTheEntityView(t *testing.T) {
	for name, tc := range map[string]struct {
		entity    string
		wantView  bool
		wantNodes int
		wantCause string
	}{
		"a commitment":     {"checkout", false, 6, "Cause: Orders, and 1 more"},
		"the model's root": {"root", false, 6, "Cause: Orders, and 1 more"},
		"another entity":   {"orders", true, 3, "Cause: Orders signal"},
	} {
		var opts graphdraw.Options
		var nodes []graph.GraphNode
		r := &Renderer{Graphs: shopGraph{}, Embeds: func() bool { return true }, Draw: func(_ context.Context, n []graph.GraphNode, _ []graph.GraphEdge, o graphdraw.Options) ([]byte, error) {
			opts, nodes = o, n
			return []byte("png"), nil
		}}
		img, _ := r.Of(context.Background(), alert(tc.entity), true, Stable{}, func(string) (card.GraphImage, bool) { return card.GraphImage{}, false })
		if opts.View != tc.wantView || len(nodes) != tc.wantNodes {
			t.Errorf("%s: View %v and %d cards drawn, want %v and %d", name, opts.View, len(nodes), tc.wantView, tc.wantNodes)
		}
		if tc.entity == "checkout" && img.Cause != tc.wantCause {
			t.Errorf("%s: cause %q, want %q", name, img.Cause, tc.wantCause)
		}
	}
}
