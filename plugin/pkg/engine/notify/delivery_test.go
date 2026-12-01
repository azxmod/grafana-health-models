package notify

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Firing, then its resolve: the card is posted, then updated. A resolve that comes while the firing's graph still
// renders replaces it: the firing's next call is answered without posting, so the card never goes back to firing.
func TestResolveAfterFiringKeepsTheOrder(t *testing.T) {
	limits(t, 2*time.Second, time.Minute, 10*time.Second)
	n, ch := renderingNotifier(t, png)
	recoveredEntity(t, n)
	notifyCall(t, n, firing("Unhealthy"))
	notifyCall(t, n, resolved("Unhealthy"))
	posts, updates := ch.seen()
	if len(posts) != 1 || len(updates) != 1 {
		t.Fatalf("%d posts, %d updates; want the card posted, then updated", len(posts), len(updates))
	}
	if _, f := updates[0].Payload.Lead(); f {
		t.Error("the update isn't the resolve")
	}

	limits(t, 30*time.Millisecond, time.Minute, 10*time.Second)
	gate := make(chan struct{})
	var first atomic.Bool
	n2, ch2 := renderingNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		if first.CompareAndSwap(false, true) {
			<-gate // the firing's graph is slow
		}
		png(w, r)
	})
	fire2, resolve2 := firing("Degraded"), resolved("Degraded")
	notifyCall(t, n2, fire2)
	resolveCode, _ := notifyCall(t, n2, resolve2)
	if code, _ := notifyCall(t, n2, fire2); code != http.StatusNoContent {
		t.Errorf("the replaced firing's call answered %d; want 204 without posting", code)
	}
	close(gate)
	if resolveCode != http.StatusNoContent { // Grafana sends it again only while it isn't delivered
		untilPosted(t, n2, resolve2)
	}
	posts, _ = ch2.seen()
	if len(posts) != 1 {
		t.Fatalf("%d posts; want only the resolve", len(posts))
	}
	if _, f := posts[0].Payload.Lead(); f {
		t.Error("the firing was posted after its resolve")
	}
}

// A newer notification that comes while an older one is being posted: the older one's post finishes, and the newer
// one updates the card after it.
func TestSupersededWhilePosting(t *testing.T) {
	limits(t, 2*time.Second, time.Minute, 10*time.Second)
	n, ch := renderingNotifier(t, png)
	recoveredEntity(t, n)
	ch.block = make(chan struct{})
	fire, resolve := firing("Unhealthy"), resolved("Unhealthy")
	done := make(chan int)
	go func() { code, _ := notifyCall(t, n, fire); done <- code }()
	// The firing's post is blocked; the resolve comes meanwhile
	time.Sleep(200 * time.Millisecond)
	resolveDone := make(chan int)
	go func() { code, _ := notifyCall(t, n, resolve); resolveDone <- code }()
	time.Sleep(100 * time.Millisecond)
	close(ch.block)
	if code := <-done; code != http.StatusNoContent {
		t.Errorf("the firing's call answered %d", code)
	}
	if code := <-resolveDone; code != http.StatusNoContent {
		untilPosted(t, n, resolve)
	}
	posts, updates := ch.seen()
	if len(posts) != 1 || len(updates) != 1 {
		t.Fatalf("%d posts, %d updates; want the firing posted, then the resolve as an update", len(posts), len(updates))
	}
	if _, f := updates[0].Payload.Lead(); f {
		t.Error("the last update isn't the resolve")
	}
}

// A mute set while the images render: the next call holds the notification back instead of posting it.
func TestMuteSetDuringARender(t *testing.T) {
	limits(t, 30*time.Millisecond, time.Minute, 10*time.Second)
	gate := make(chan struct{})
	n, ch := renderingNotifier(t, func(w http.ResponseWriter, r *http.Request) { <-gate; png(w, r) })
	p := firing("Unhealthy")
	if code, _ := notifyCall(t, n, p); code != http.StatusServiceUnavailable {
		t.Fatalf("answered %d; want 503 while rendering", code)
	}
	if err := n.messages.SetMute(card.GroupKey(p), records.Mute{Muted: card.Muted{Until: time.Now().Add(time.Hour), By: "admin"}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// Held back now: answered at once, without drawing
	if code, _ := notifyCall(t, n, p); code != http.StatusNoContent {
		t.Fatalf("answered %d; want 204 held back", code)
	}
	close(gate)
	if posts, _ := ch.seen(); len(posts) != 0 {
		t.Fatalf("posted %d cards while muted", len(posts))
	}
	if m, ok := n.messages.MuteOf(card.GroupKey(p), time.Now()); !ok || m.Held == nil {
		t.Error("the notification wasn't held back")
	}
	if len(n.jobs.jobs) != 0 {
		t.Error("the render state is kept after the notification was held back")
	}
}

// Notifications off and Graph image off answer at once without rendering, with images configured.
func TestSwitchesOffDontRender(t *testing.T) {
	var renders atomic.Int32
	count := func(w http.ResponseWriter, r *http.Request) { renders.Add(1); png(w, r) }
	n, ch := renderingNotifier(t, count)
	n.pics.NoImages = true
	if code, _ := notifyCall(t, n, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("Graph image off: %d", code)
	}
	if posts, _ := ch.seen(); len(posts) != 1 || posts[0].Image.Dark != "" || posts[0].Image.Light != "" || posts[0].Image.Problem != "" {
		t.Errorf("Graph image off: posts %+v; want the card without a graph or a problem line", posts)
	}
	n2, ch2 := renderingNotifier(t, count)
	n2.ops = offOps
	if code, _ := notifyCall(t, n2, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("Notifications off: %d", code)
	}
	if posts, _ := ch2.seen(); len(posts) != 0 {
		t.Error("Notifications off posted a card")
	}
	if renders.Load() != 0 {
		t.Errorf("%d renders with the switches off", renders.Load())
	}
}
