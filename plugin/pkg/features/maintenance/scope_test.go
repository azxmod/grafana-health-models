package maintenance

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

func TestMaintenanceCoversTheEntityAndWhatIsBelowIt(t *testing.T) {
	x := newFixture(t)
	addWindow(t, x, hmmaint.Window{Targets: entities("checkout"), End: in(time.Hour)})
	for entity, want := range map[string]bool{"checkout": true, "payments": true, "search": false, "web": false} {
		got := x.w.Hold(context.Background(), on(entity, "firing", "Unhealthy"), time.Now()) != nil
		if got != want {
			t.Errorf("%s in maintenance = %v, want %v", entity, got, want)
		}
	}
	// Not before the start or after the end
	x = newFixture(t)
	addWindow(t, x, hmmaint.Window{ID: "b", Targets: entities("search"), Start: in(time.Hour), End: in(2 * time.Hour)})
	addWindow(t, x, hmmaint.Window{ID: "c", Targets: entities("web"), Start: in(-2 * time.Hour), End: in(-time.Hour)})
	for entity := range map[string]bool{"search": true, "web": true} {
		if x.w.Hold(context.Background(), on(entity, "firing", "Unhealthy"), time.Now()) != nil {
			t.Errorf("%s should not be in maintenance", entity)
		}
	}
}

// failingShop is the shop's graph with states: web has checkout and search, checkout has payments, payments has storage.
// states and own say which entities fail, and which of them through their own signals.
func failingShop(reads *atomic.Int32, states, own map[string]string) graph.GraphReader {
	return func(context.Context, string) ([]graph.GraphNode, []graph.GraphEdge, error) {
		if reads != nil {
			reads.Add(1)
		}
		var nodes []graph.GraphNode
		for _, id := range []string{"web", "checkout", "payments", "storage", "search"} {
			nodes = append(nodes, graph.GraphNode{ID: id, Title: strings.ToUpper(id[:1]) + id[1:], State: states[id], IssueState: own[id]})
		}
		return nodes, []graph.GraphEdge{{Source: "web", Target: "checkout"}, {Source: "web", Target: "search"}, {Source: "checkout", Target: "payments"}, {Source: "payments", Target: "storage"}}, nil
	}
}

// reading makes the windows read the graph with read from now on (the graph read before is forgotten).
func (x fixture) reading(read graph.GraphReader) {
	x.w.graphs = read
	x.w.graphsSeen = graphCache{}
}

func TestAlertAboveAWindowIsHeldWhileOnlyCoveredEntitiesFail(t *testing.T) {
	x := newFixture(t)
	states := map[string]string{"storage": "Unhealthy", "payments": "Unhealthy", "checkout": "Unhealthy", "web": "Unhealthy"}
	own := map[string]string{"storage": "Unhealthy"}
	x.reading(failingShop(nil, states, own))
	addWindow(t, x, hmmaint.Window{Targets: entities("storage"), End: in(time.Hour), Reason: "Storage upgrade"})

	// Checkout fails only through payments and storage: held, and the card names the entity in maintenance
	h := x.w.holdOf(context.Background(), on("checkout", "firing", "Unhealthy"), time.Now())
	if h == nil || strings.Join(h.via, ",") != "Storage" || !h.until.Equal(h.w.End) {
		t.Fatalf("hold: %+v", h)
	}
	x.send(t, on("checkout", "firing", "Unhealthy"))
	if len(x.f.Calls) != 0 {
		t.Fatalf("posted while only the window's entities fail: %v", x.f.Calls)
	}
	// An open card says which entity is in maintenance
	y := newFixture(t)
	y.reading(failingShop(nil, nil, nil))
	y.send(t, on("checkout", "firing", "Unhealthy"))
	y.reading(failingShop(nil, states, own))
	win := addWindow(t, y, hmmaint.Window{Targets: entities("storage"), End: in(time.Hour)})
	y.w.changed(context.Background(), win)
	if s := notifytest.LastUpdate(t, y.f); !strings.Contains(s, `"text":"Maintenance (Storage), until {{DATE(2`) {
		t.Errorf("card above the window:\n%s", s)
	}

	// A second failing entity outside the window: the alert posts as normal
	states["search"], own["search"] = "Unhealthy", "Unhealthy"
	x.reading(failingShop(nil, states, own))
	x.send(t, on("web", "firing", "Unhealthy"))
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PostCard {
		t.Errorf("web with search failing too: %v", x.f.Calls)
	}
	// Checkout's own signals failing is not maintenance's to hide either
	own["checkout"] = "Degraded"
	x.reading(failingShop(nil, states, own))
	if h := x.w.holdOf(context.Background(), on("checkout", "firing", "Unhealthy"), time.Now()); h != nil {
		t.Errorf("own signals failing, held: %+v", h)
	}
}

func TestAlertAboveAWindowPostsOnceAnotherEntityFails(t *testing.T) {
	x := newFixture(t)
	states := map[string]string{"storage": "Unhealthy", "payments": "Unhealthy", "checkout": "Unhealthy"}
	x.reading(failingShop(nil, states, map[string]string{"storage": "Unhealthy"}))
	addWindow(t, x, hmmaint.Window{Targets: entities("storage"), End: in(time.Hour)})
	x.send(t, on("checkout", "firing", "Unhealthy"))
	if len(x.f.Calls) != 0 {
		t.Fatalf("calls: %v", x.f.Calls)
	}
	// Payments fails through its own signals: the watcher's next round posts the held alert
	x.reading(failingShop(nil, states, map[string]string{"storage": "Unhealthy", "payments": "Degraded"}))
	x.w.Round(context.Background())
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PostCard {
		t.Errorf("after a second failure: %v", x.f.Calls)
	}
}

func TestTheGraphIsReadOnceForSeveralNotifications(t *testing.T) {
	var reads atomic.Int32
	x := newFixture(t)
	x.reading(failingShop(&reads, map[string]string{"storage": "Unhealthy"}, nil))
	addWindow(t, x, hmmaint.Window{Targets: entities("storage"), End: in(time.Hour)})
	for i := 0; i < 5; i++ {
		x.w.Hold(context.Background(), on("checkout", "firing", "Unhealthy"), time.Now())
		x.w.Hold(context.Background(), on("search", "firing", "Unhealthy"), time.Now())
	}
	if reads.Load() != 1 {
		t.Errorf("the graph was read %d times", reads.Load())
	}
}
