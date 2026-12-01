package images

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graphdraw"
)

// stored answers the graph the way a stale poll does: the alerted entity Healthy. failFresh makes a fresh read fail.
type stored struct {
	queries   []map[string]any
	failFresh bool
}

func (s *stored) QueryFramesBetween(_ context.Context, q map[string]any, _, _ string) ([]frames.Frame, error) {
	s.queries = append(s.queries, q)
	if fresh, _ := q["fresh"].(bool); fresh && s.failFresh {
		return nil, errors.New("throttled")
	}
	return []frame{{
		Name: "nodes",
		Cols: map[string][]any{"id": {"checkout", "root"}, "title": {"Checkout", "Shop"}, "state": {"Healthy", "Healthy"}},
	}}, nil
}

type frame = frames.Frame

func firing(state string) card.Payload {
	return card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"model_id": "/m", "model": "shop", "entity": "checkout", "state": state}}}}
}

// drawn is the checkout node's state in the graph the renderer draws.
func drawnWith(t *testing.T, r *Renderer, run func()) (checkout string) {
	t.Helper()
	r.Draw = func(_ context.Context, nodes []graph.GraphNode, _ []graph.GraphEdge, _ graphdraw.Options) ([]byte, error) {
		for _, n := range nodes {
			if n.ID == "checkout" {
				checkout = n.State
			}
		}
		return []byte("png"), nil
	}
	run()
	return checkout
}

// A firing alert's image reads fresh states and draws the alerted entity in the state the alert says, also when the read
// (even the stored fallback) still says Healthy; a recovered one is as read and not fresh. The watcher's redraw
// (Image) does the same.
func TestFiringImageIsFreshAndAlignedToTheAlert(t *testing.T) {
	for name, tc := range map[string]struct {
		payload   card.Payload
		failFresh bool
		wantState string
		wantFresh bool
	}{
		"firing":                       {firing("Degraded"), false, "Degraded", true},
		"firing, the fresh read fails": {firing("Degraded"), true, "Degraded", true},
		"recovered":                    {card.Payload{Alerts: []card.Alert{{Status: "resolved", Labels: map[string]string{"model_id": "/m", "model": "shop", "entity": "checkout", "state": "Degraded"}}}}, false, "Healthy", false},
	} {
		s := &stored{failFresh: tc.failFresh}
		r := &Renderer{Graphs: s, Embeds: func() bool { return true }}
		got := drawnWith(t, r, func() {
			r.Of(context.Background(), tc.payload, true, Stable{}, func(string) (card.GraphImage, bool) { return card.GraphImage{}, false })
		})
		if got != tc.wantState {
			t.Errorf("%s: Of drew Checkout %q, want %q", name, got, tc.wantState)
		}
		if fresh, _ := s.queries[0]["fresh"].(bool); fresh != tc.wantFresh {
			t.Errorf("%s: Of's first read fresh = %v, want %v", name, fresh, tc.wantFresh)
		}

		s2 := &stored{failFresh: tc.failFresh}
		r2 := &Renderer{Graphs: s2, Embeds: func() bool { return true }, Attaches: func() bool { return true }}
		state := ""
		if tc.wantFresh {
			state = "Degraded"
		}
		got = drawnWith(t, r2, func() { r2.Image(context.Background(), "shop", "/m", "checkout", state, Stable{}) })
		if got != tc.wantState {
			t.Errorf("%s: Image drew Checkout %q, want %q", name, got, tc.wantState)
		}
	}
}
