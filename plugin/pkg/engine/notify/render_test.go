package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graphdraw"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/images"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// cardsChannel records the cards it was asked to post and update (safe across goroutines); fail makes that many
// posts fail first, and block holds each post until it's closed.
type cardsChannel struct {
	mu      sync.Mutex
	posts   []card.Notice
	updates []card.Notice
	fail    int
	block   chan struct{}
}

var _ card.Poster = (*cardsChannel)(nil)

func (c *cardsChannel) Name() string { return "chat" }

func (c *cardsChannel) Post(_ context.Context, _ string, n card.Notice) (card.Ref, error) {
	if c.block != nil {
		<-c.block
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fail > 0 {
		c.fail--
		return card.Ref{}, errors.New("channel down")
	}
	c.posts = append(c.posts, n)
	return card.Ref{Kind: "chat", ID: json.RawMessage(`"m1"`)}, nil
}

func (c *cardsChannel) seen() (posts, updates []card.Notice) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]card.Notice(nil), c.posts...), append([]card.Notice(nil), c.updates...)
}

type updatingChannel struct{ *cardsChannel }

var _ card.Updater = updatingChannel{}

func (c updatingChannel) Update(_ context.Context, _ card.Ref, n card.Notice) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.updates = append(c.updates, n)
	return nil
}

func (c updatingChannel) Reply(context.Context, card.Ref, []card.ThreadLine, time.Time) error {
	return nil
}

// fakeUploads links each upload by its name; block holds uploads (ignoring their context) until it's closed.
type fakeUploads struct{ block chan struct{} }

func (f fakeUploads) Upload(_ context.Context, name string, _ []byte, _ time.Time) (string, error) {
	if f.block != nil {
		<-f.block
	}
	return "https://img/c/" + name, nil
}

func (fakeUploads) Link(name string, _ time.Time) (string, error) {
	return "https://img/c/" + name, nil
}

// drawVia is an images.DrawFunc answered by an HTTP handler: the PNG it writes, an error for any other status or a
// context that ended.
func drawVia(h http.HandlerFunc) images.DrawFunc {
	return func(ctx context.Context, _ []graph.GraphNode, _ []graph.GraphEdge, _ graphdraw.Options) ([]byte, error) {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/draw", nil).WithContext(ctx))
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if rec.Code != http.StatusOK {
			return nil, fmt.Errorf("drawing answered %d", rec.Code)
		}
		return rec.Body.Bytes(), nil
	}
}

// renderingNotifier is a notifier with an updating channel and graph images on a Grafana that answers the graph query
// (graphHandler), its drawings answered by draw.
func renderingNotifier(t *testing.T, draw http.HandlerFunc) (*Notifier, *cardsChannel) {
	state := "Unhealthy"
	srv := httptest.NewServer(graphHandler(&state, new(int)))
	t.Cleanup(srv.Close)
	ch := &cardsChannel{}
	return &Notifier{channels: map[string]card.Poster{"chat": updatingChannel{ch}}, messages: newRecords(t.TempDir()), ops: shopOps,
		pics: images.Renderer{Graphs: newHTTPGraphs(srv.URL, srv.Client()), Images: fakeUploads{}, Theme: "both", Draw: drawVia(draw)}}, ch
}

func png(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write([]byte("png"))
}

func notifyCall(t *testing.T, n *Notifier, p card.Payload) (int, time.Duration) {
	t.Helper()
	// Grafana's Alertmanager has what it notifies about: a resolve is no longer active there
	if v, ok := alertmanagers.Load(n); ok {
		if _, firing := p.Lead(); !firing {
			v.(*notifytest.Alertmanager).Seen(p)
		}
	}
	b, _ := json.Marshal(p)
	w := httptest.NewRecorder()
	start := time.Now()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(b)))
	return w.Code, time.Since(start)
}

// untilPosted calls notify again, as Grafana's next flushes do, until it answers anything but 503.
func untilPosted(t *testing.T, n *Notifier, p card.Payload) (code, calls int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		code, _ := notifyCall(t, n, p)
		calls++
		if code != http.StatusServiceUnavailable {
			return code, calls
		}
	}
	t.Fatal("still 503 after 5 s")
	return 0, calls
}

// limits sets the delivery's waits for a test.
func limits(t *testing.T, answer, render, hung time.Duration) {
	a, r, h := answerWait, imageLimit, hungAfter
	answerWait, imageLimit, hungAfter = answer, render, hung
	t.Cleanup(func() { answerWait, imageLimit, hungAfter = a, r, h })
}

func firing(state string) card.Payload {
	return card.Payload{Alerts: []card.Alert{alert("firing", state)}}
}
func resolved(state string) card.Payload {
	return card.Payload{Alerts: []card.Alert{alert("resolved", state)}}
}

// The wait follows the check interval: a call answers before Grafana cuts it at the group interval.
func TestCallWaitFollowsTheCheckInterval(t *testing.T) {
	for check, want := range map[time.Duration]time.Duration{
		10 * time.Second: 5 * time.Second,
		30 * time.Second: 20 * time.Second,
		time.Minute:      20 * time.Second,
		5 * time.Minute:  20 * time.Second,
		3 * time.Second:  time.Second,
	} {
		if got := callWait(check); got != want {
			t.Errorf("check %v: wait %v, want %v", check, got, want)
		}
	}
}

// With the rules checking every 10 s, a call whose images aren't ready answers 503 after 5 s, not 20 s.
func TestCallAnswersWithinTheCheckInterval(t *testing.T) {
	// The default answerWait (20 s); a render limit just past the wait, so the hung render ends soon after
	limits(t, 20*time.Second, 7*time.Second, 10*time.Second)
	n, _ := renderingNotifier(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	n.SetCheck(10 * time.Second)
	b, _ := json.Marshal(firing("Unhealthy"))
	w := httptest.NewRecorder()
	start := time.Now()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(b)))
	if took := time.Since(start); w.Code != http.StatusServiceUnavailable || took < 4*time.Second || took > 7*time.Second {
		t.Fatalf("answered %d after %v; want 503 after about 5 s", w.Code, took)
	}
}

// A card whose images are ready within answerWait is posted in the first call.
func TestWarmCardPostsInTheFirstCall(t *testing.T) {
	limits(t, 2*time.Second, time.Minute, 10*time.Second)
	n, ch := renderingNotifier(t, png)
	if code, _ := notifyCall(t, n, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("answered %d; want 204 in the first call", code)
	}
	if posts, _ := ch.seen(); len(posts) != 1 || posts[0].Image.Dark == "" {
		t.Fatalf("posts %+v; want the card with its graph", posts)
	}
}

// Images that are not ready: each call waits answerWait and answers 503 with notReady; once the images' limit
// has passed a call posts the card without the graph, saying why, and the state is gone.
func TestNotifyAnswers503WhileTheGraphRenders(t *testing.T) {
	limits(t, 50*time.Millisecond, 300*time.Millisecond, 10*time.Second)
	n, ch := renderingNotifier(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	p := firing("Unhealthy")
	b, _ := json.Marshal(p)
	w := httptest.NewRecorder()
	start := time.Now()
	n.HandleNotify(w, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(b)))
	if w.Code != http.StatusServiceUnavailable || time.Since(start) > 200*time.Millisecond ||
		!strings.Contains(w.Body.String(), notReady) {
		t.Fatalf("first call: %d %q after %v; want 503 %q after answerWait", w.Code, w.Body, time.Since(start), notReady)
	}
	if n.jobs.waiting() != 1 {
		t.Error("the render isn't counted as waiting")
	}
	if code, _ := untilPosted(t, n, p); code != http.StatusNoContent {
		t.Fatalf("answered %d; want 204", code)
	}
	posts, _ := ch.seen()
	if len(posts) != 1 || posts[0].Image.Problem != "drawing the graph failed (timeout)" || posts[0].Image.Dark != "" {
		t.Fatalf("posts %+v; want one card without the graph, with the timeout line", posts)
	}
	if len(n.jobs.jobs) != 0 || len(n.jobs.latest) != 0 || n.jobs.waiting() != 0 {
		t.Error("the render state is kept after the card was posted")
	}
}

// A render whose goroutine never ends (an upload ignoring its context): past imageLimit and hungAfter a call posts
// the card without the graph.
func TestHungRenderPostsWithoutTheGraph(t *testing.T) {
	limits(t, 30*time.Millisecond, 50*time.Millisecond, 0)
	n, ch := renderingNotifier(t, png)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	n.pics.Images = fakeUploads{block: block}
	p := firing("Unhealthy")
	if code, _ := untilPosted(t, n, p); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	posts, _ := ch.seen()
	if len(posts) != 1 || posts[0].Image.Problem != "the images took longer than 50ms" {
		t.Fatalf("posts %+v; want the card without the graph, saying the renders took too long", posts)
	}
}

// Calls after the first don't render again; a failed post (502) keeps the images for the next flush.
func TestOneRenderAndAFailedPostKeepsTheImages(t *testing.T) {
	limits(t, 50*time.Millisecond, time.Minute, 10*time.Second)
	var renders atomic.Int32
	n, ch := renderingNotifier(t, func(w http.ResponseWriter, r *http.Request) {
		renders.Add(1)
		time.Sleep(150 * time.Millisecond)
		png(w, r)
	})
	ch.fail = 1
	p := firing("Unhealthy")
	codes := []int{}
	for len(codes) < 10 {
		code, _ := notifyCall(t, n, p)
		codes = append(codes, code)
		if code == http.StatusNoContent {
			break
		}
	}
	if !slicesContain(codes, http.StatusServiceUnavailable) || !slicesContain(codes, http.StatusBadGateway) ||
		codes[len(codes)-1] != http.StatusNoContent {
		t.Fatalf("answers %v; want 503 while rendering, 502 for the failed post, then 204", codes)
	}
	posts, _ := ch.seen()
	if len(posts) != 1 || posts[0].Image.Dark == "" {
		t.Fatalf("posts %+v; want the card with its graph", posts)
	}
	if renders.Load() != 2 {
		t.Errorf("%d renders; want one per theme for the notification", renders.Load())
	}
}

// failedUploads is a storage account that can't be reached: every upload fails.
type failedUploads struct{}

func (failedUploads) Upload(context.Context, string, []byte, time.Time) (string, error) {
	return "", errors.New("dial tcp: lookup account.blob.core.windows.net: no such host")
}

func (failedUploads) Link(name string, _ time.Time) (string, error) {
	return "https://img/c/" + name, nil
}

// A good render whose upload fails: the chat card says so (the rendered PNG, kept for email, doesn't hide it), and
// the email of the same notice still attaches the image.
func TestFailedUploadIsShownOnTheCard(t *testing.T) {
	limits(t, 2*time.Second, 5*time.Second, 10*time.Second)
	n, ch := renderingNotifier(t, png)
	n.pics.Images = failedUploads{}
	if code, _ := untilPosted(t, n, firing("Unhealthy")); code != http.StatusNoContent {
		t.Fatalf("answered %d; want 204", code)
	}
	posts, _ := ch.seen()
	if len(posts) != 1 {
		t.Fatalf("%d posts; want 1", len(posts))
	}
	img := posts[0].Image
	if img.Dark != "" || img.Light != "" || img.Problem != "the upload to storage failed" || img.PNG == "" {
		t.Fatalf("image %+v; want no links, the upload problem and the rendered PNG", img)
	}
	b, _ := json.Marshal(card.AdaptiveMessage(posts[0]))
	if !strings.Contains(string(b), "Graph not shown: the upload to storage failed") || strings.Contains(string(b), `"type":"Image"`) {
		t.Errorf("card %s; want the Graph not shown line and no image", b)
	}
	if e := card.EmailMessage(posts[0]); len(e.Image) == 0 || strings.Contains(e.HTML, "No image") {
		t.Errorf("email image %d bytes, HTML says no image: %v; want the PNG attached", len(e.Image), strings.Contains(e.HTML, "No image"))
	}
}

func slicesContain(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// The same content is the same notification: the key leaves out what the card doesn't show.
func TestRenderKeyIsWhatTheCardShows(t *testing.T) {
	a, b := firing("Unhealthy"), firing("Unhealthy")
	b.ExternalURL = "https://other/"
	b.Alerts[0].Annotations = map[string]string{"x": "y"}
	if renderKey(a) != renderKey(b) {
		t.Error("annotations or the external URL changed the key")
	}
	if renderKey(a) == renderKey(firing("Degraded")) || renderKey(a) == renderKey(resolved("Unhealthy")) {
		t.Error("a different state has the same key")
	}
}
