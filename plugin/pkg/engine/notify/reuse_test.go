package notify

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
)

// reusingNotifier is a notifier on a Grafana that answers the graph query (graphHandler, with the nested model in
// state) and draws (counted).
func reusingNotifier(t *testing.T, state *string, alerts *int, renders *atomic.Int32, render http.HandlerFunc) (*Notifier, *cardsChannel) {
	srv := httptest.NewServer(graphHandler(state, alerts))
	t.Cleanup(srv.Close)
	ch := &cardsChannel{}
	counted := func(w http.ResponseWriter, r *http.Request) { renders.Add(1); render(w, r) }
	return &Notifier{channels: map[string]card.Poster{"chat": updatingChannel{ch}}, messages: newRecords(t.TempDir()), ops: shopOps,
		pics: images.Renderer{Graphs: newHTTPGraphs(srv.URL, srv.Client()), Images: fakeUploads{}, Draw: drawVia(counted)}}, ch
}

// A repeat of a notification whose graph hasn't changed (the alert's times differ, nothing else) reuses the card's
// images; a changed state in the graph renders again.
func TestUnchangedGraphReusesTheImages(t *testing.T) {
	limits(t, 5*time.Second, time.Minute, 10*time.Second)
	state := "Unhealthy"
	var renders atomic.Int32
	n, ch := reusingNotifier(t, &state, new(int), &renders, png)
	p := firing("Unhealthy")
	if code, _ := untilPosted(t, n, p); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	first := renders.Load()
	if first < 1 {
		t.Fatalf("%d renders for the first card; want the graph in the image theme", first)
	}

	repeat := firing("Unhealthy")
	repeat.Alerts[0].EndsAt = repeat.Alerts[0].EndsAt.Add(time.Minute) // a different notification, the same graph
	if code, _ := untilPosted(t, n, repeat); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	if got := renders.Load(); got != first {
		t.Errorf("%d renders after the repeat; want the %d of the first card", got, first)
	}
	posts, updates := ch.seen()
	if len(posts) != 1 || len(updates) != 1 || updates[0].Image.Dark == "" || updates[0].Image.Dark != posts[0].Image.Dark {
		t.Fatalf("posts %d, updates %+v; want the card updated with the same images", len(posts), updates)
	}

	state = "Degraded" // the nested model changed
	changed := firing("Unhealthy")
	changed.Alerts[0].EndsAt = changed.Alerts[0].EndsAt.Add(2 * time.Minute)
	if code, _ := untilPosted(t, n, changed); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	if got := renders.Load(); got <= first {
		t.Errorf("%d renders after the graph changed; want new ones", got)
	}
}

// A drawing or upload that failed is not the card's image: the card says the graph isn't shown, and
// the next notification draws again.
func TestIncompleteRenderIsNotTheImage(t *testing.T) {
	limits(t, 5*time.Second, time.Minute, 10*time.Second)
	state := "Unhealthy"
	var renders atomic.Int32
	n, ch := reusingNotifier(t, &state, new(int), &renders, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusRequestTimeout) })
	if code, _ := untilPosted(t, n, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	posts, _ := ch.seen()
	if len(posts) != 1 || posts[0].Image.Dark != "" || posts[0].Image.Light != "" || posts[0].Image.Problem != "drawing the graph failed" {
		t.Fatalf("posts %+v; want the card without an image, saying the drawing failed", posts)
	}
	before := renders.Load()
	repeat := firing("Unhealthy")
	repeat.Alerts[0].EndsAt = repeat.Alerts[0].EndsAt.Add(time.Minute)
	untilPosted(t, n, repeat)
	if renders.Load() <= before {
		t.Error("the next notification didn't render again")
	}
}

// What the graph draws besides the states counts: a second alert on an entity whose state didn't change, and an alert
// that resolves, each render again.
func TestAlertBadgeChangeRendersAgain(t *testing.T) {
	limits(t, 5*time.Second, time.Minute, 10*time.Second)
	state, alerts := "Unhealthy", 1
	var renders atomic.Int32
	n, _ := reusingNotifier(t, &state, &alerts, &renders, png)
	call := func(minutes int) {
		t.Helper()
		p := firing("Unhealthy")
		p.Alerts[0].EndsAt = p.Alerts[0].EndsAt.Add(time.Duration(minutes) * time.Minute)
		if code, _ := untilPosted(t, n, p); code != http.StatusNoContent {
			t.Fatalf("answered %d", code)
		}
	}
	call(0)
	first := renders.Load()
	call(1)
	if renders.Load() != first {
		t.Fatalf("%d renders after an unchanged repeat; want %d", renders.Load(), first)
	}
	alerts = 2 // a second alert on the same entity
	call(2)
	second := renders.Load()
	if second <= first {
		t.Fatal("a second alert didn't render again")
	}
	alerts = 1 // one of them resolved
	call(3)
	if renders.Load() <= second {
		t.Fatal("an alert resolving didn't render again")
	}
}
