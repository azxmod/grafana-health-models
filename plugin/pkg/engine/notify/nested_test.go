package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// fakeGraphs answers the graph query (nodes and edges frames as the datasource returns them) with the nested
// Payments model under Checkout in the given state.
func fakeGraphs(t *testing.T, state *string) httpGraphs {
	srv := httptest.NewServer(graphHandler(state, new(int)))
	t.Cleanup(srv.Close)
	return newHTTPGraphs(srv.URL, srv.Client())
}

// graphHandler is fakeGraphs's Grafana; alerts is the Checkout entity's active alerts badge.
func graphHandler(state *string, alerts *int) http.HandlerFunc {
	entity := "Unhealthy"
	return graphHandlerOf(state, alerts, &entity)
}

// graphHandlerOf is graphHandler with the state of the Checkout entity itself in entity.
func graphHandlerOf(state *string, alerts *int, entity *string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ds/query" || r.Header.Get("Authorization") != "Bearer sa" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		nested := "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop-payments"
		frame := func(name string, fields []string, values ...[]any) map[string]any {
			var fs []any
			for _, f := range fields {
				fs = append(fs, map[string]string{"name": f})
			}
			return map[string]any{"schema": map[string]any{"name": name, "fields": fs}, "data": map[string]any{"values": values}}
		}
		var q struct {
			Queries []struct {
				ModelID string `json:"modelId"`
			} `json:"queries"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		if len(q.Queries) > 0 && q.Queries[0].ModelID == nested {
			// The nested model: its root has the model's name
			_ = json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{"A": map[string]any{"frames": []any{
				frame("nodes", []string{"id", "title", "state"},
					[]any{"shop-payments", "gateway"}, []any{"Payments", "Payment gateway"}, []any{*state, "Healthy"}),
				frame("edges", []string{"id", "source", "target"}, []any{"a"}, []any{"shop-payments"}, []any{"gateway"}),
			}}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": map[string]any{"A": map[string]any{"frames": []any{
			frame("nodes", []string{"id", "title", "state", "nestedModel", "nestedModelName", "nestedEntity", "activeAlerts"},
				[]any{"shop", "checkout", "payments", "search-pay"}, []any{"Shop", "Checkout", "Payments", "Search payments"},
				[]any{"Unhealthy", *entity, *state, "Unhealthy"}, []any{"", "", nested, nested + "-search"}, []any{"", "", "shop-payments", "shop-payments-search"}, []any{"", "", "", ""}, []any{0, *alerts, 0, 0}),
			frame("edges", []string{"id", "source", "target"},
				[]any{"a", "b", "c"}, []any{"shop", "checkout", "shop"}, []any{"checkout", "payments", "search-pay"}),
		}}}})
	}
}

func TestCardShowsNestedModels(t *testing.T) {
	// The card is the one image, with the nested models opened along the failing path: no line or toggle for them
	s := cardJSON(t, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{Dark: "https://img/d.png"})
	for _, unwanted := range []string{"Nested models", `"text":"Graphs"`, "Action.ToggleVisibility", "nestedGraphs"} {
		if strings.Contains(s, unwanted) {
			t.Errorf("card: unwanted %s:\n%s", unwanted, s)
		}
	}
}

func TestWatcherPostsDependencyChanges(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	state := "Unhealthy"
	n.pics.Graphs = fakeGraphs(t, &state)
	ctx := context.Background()
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	_, deps := n.pics.Of(ctx, p, false, images.Stable{}, nil)
	if err := n.send(ctx, p, card.GraphImage{}, deps); err != nil {
		t.Fatal(err)
	}
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(p))
	n.check(ctx, key) // nothing changed
	state = "Healthy"
	ageImages(t, n, key)
	n.check(ctx, key)
	n.check(ctx, key) // the same again
	if len(f.Replies) != 0 {
		t.Fatalf("replied within the minute of the change: %v", f.Replies)
	}
	// The change waits for its minute to end, in case the card's own change comes with it (stored: it survives a stop)
	c, _ := n.messages.Get(key)
	if c.Timeline.Pending == nil || len(c.Timeline.Pending.Lines) != 1 {
		t.Fatalf("pending: %+v", c.Timeline.Pending)
	}
	tl := c.Timeline.Clone()
	tl.Pending.At = tl.Pending.At.Add(-2 * time.Minute)
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	n.check(ctx, key)
	n.check(ctx, key)
	want := []string{
		"POST /teams/v3/conversations",
		"PUT /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1",  // the card, redrawn
		"POST /teams/v3/conversations/19:chan@thread.tacv2%3Bmessageid=1/activities/1", // the change in its thread
	}
	if strings.Join(f.Calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(f.Calls, "\n"), strings.Join(want, "\n"))
	}
	b, _ := json.Marshal(f.Replies[0])
	if s := string(b); !strings.Contains(s, `"text":"Payments  Healthy"`) ||
		strings.Contains(s, "Action.OpenUrl") {
		t.Errorf("reply: want the change, without a link:\n%s", s)
	}
}
