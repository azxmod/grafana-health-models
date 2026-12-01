package graph

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// asked records the graph queries the card's image reads make.
type asked struct{ queries []map[string]any }

func (a *asked) QueryFramesBetween(_ context.Context, q map[string]any, _, _ string) ([]frames.Frame, error) {
	a.queries = append(a.queries, q)
	return nil, nil
}

// The card's image opens the nested models along the failing path: its reads ask for it in the words the datasource
// reads ("failing"; a bare `true` is off there), and a datasource that took the query as it is would draw only the top
// model, the nested ones failing as plain cards.
func TestImageReadsAskToOpenTheFailingPath(t *testing.T) {
	a := &asked{}
	ctx := context.Background()
	_, _, _ = ReadFailing(ctx, a, "m", "checkout")
	_, _, _ = ReadImage(ctx, a, "m", "checkout", false)
	if len(a.queries) != 2 {
		t.Fatalf("%d queries, want 2", len(a.queries))
	}
	for _, q := range a.queries {
		b, _ := json.Marshal(q)
		if q["expandNested"] != "failing" || q["entity"] != "checkout" {
			t.Errorf("query %s: want expandNested failing below the entity", b)
		}
	}
	// the model's own graph opens nothing
	a.queries = nil
	_, _, _ = ReadOwnImage(ctx, a, "m", false)
	if _, ok := a.queries[0]["expandNested"]; ok {
		t.Errorf("the own graph asks to expand: %v", a.queries[0])
	}
}
