package notify

import (
	"context"
	"net/http"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// graphAsks records the graph queries the notifier makes.
type graphAsks struct {
	base    graph.Querier
	queries []map[string]any
}

func (g *graphAsks) QueryFramesBetween(ctx context.Context, q map[string]any, from, to string) ([]frames.Frame, error) {
	g.queries = append(g.queries, q)
	return g.base.QueryFramesBetween(ctx, q, from, to)
}

// expanding says whether any of the graph queries asked to open the nested models.
func (g *graphAsks) expanding() bool {
	for _, q := range g.queries {
		if q["queryType"] == "graph" && q["expandNested"] != nil {
			return true
		}
	}
	return false
}

// The looks that only need the entity's own node (is the alert gone, does the entity still fail) read the model's plain
// graph, never the nested models: a nested chain read live (Azure: entities and relationships of each model) would pass the
// read's 10 s and a card whose alert is gone would stay open.
func TestGoneAndEscalationLooksDoNotOpenTheNestedModels(t *testing.T) {
	n, _, _ := holdingNotifier(t)
	asks := &graphAsks{base: n.pics.Graphs}
	n.pics.Graphs = asks

	// escalation: a resolve while the entity still fails is held, after reading its node
	degraded := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	if code, _ := notifyCall(t, n, degraded); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	asks.queries = nil // (the card's own image read the failing path when it was posted)
	if code, _ := notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}}); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	read := 0
	for _, q := range asks.queries {
		if q["queryType"] == "graph" {
			read++
		}
	}
	if read == 0 {
		t.Fatal("the held resolve did not read the entity's graph")
	}
	if asks.expanding() {
		t.Errorf("the escalation look asked to open the nested models: %v", asks.queries)
	}

	// gone: the alert is no longer active; the look reads the entity's node
	asks.queries = nil
	key := degradedKey(degraded)
	c, _ := n.messages.Get(key)
	n.closeGone(t.Context(), key, c, c.At)
	if len(asks.queries) == 0 {
		t.Fatal("the gone look did not read the graph")
	}
	if asks.expanding() {
		t.Errorf("the gone look asked to open the nested models: %v", asks.queries)
	}
}
