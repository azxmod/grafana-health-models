package timeline

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
)

func testStore(t *testing.T) Store {
	t.Helper()
	d, err := db.Open(context.Background(), db.Config{SQLitePath: filepath.Join(t.TempDir(), db.SQLiteFile)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return Store{H: func() (*db.DB, error) { return d, nil }}
}

func get(t *testing.T, h http.HandlerFunc, target string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

func answer(t *testing.T, w *httptest.ResponseRecorder) Answer {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var a Answer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// The store keeps the events with the alert's names in their detail, an image by the hash of its bytes, and an event
// twice stored is once.
func TestStoreKeepsEventsAndImages(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	fired := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	id, err := s.PutImage(ctx, "dark", b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := s.PutImage(ctx, "dark", b.Bytes()); again != id {
		t.Error("the same bytes got another id")
	}
	e := alertevents.Event{Model: "m", Entity: "checkout", Fired: fired, At: fired, Kind: alertevents.Fired, Actor: alertevents.Azure,
		Commitment: "Checkout", ModelName: "shop", Detail: map[string]any{"severity": "Sev1"}, Image: id}
	for range 2 {
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	events, _, err := s.read(ctx, "m", "Checkout", fired)
	if err != nil || len(events) != 1 {
		t.Fatalf("events %+v %v", events, err)
	}
	var detail map[string]any
	_ = json.Unmarshal([]byte(events[0].Detail), &detail)
	if detail["commitment"] != "Checkout" || detail["model"] != "shop" || detail["severity"] != "Sev1" || events[0].ImageID != id {
		t.Errorf("stored %+v", events[0])
	}
	if got, ok, _ := s.Image(ctx, id); !ok || !bytes.Equal(got, b.Bytes()) {
		t.Error("the image didn't come back")
	}
}

// The timeline of an alert raised again within its incident (Degraded to Unhealthy: another fired time) is the whole
// incident's, the History view's way in; the image resource serves a stored PNG for good and refuses a bad id.
func TestTimelineResources(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	tl := &Timeline{Store: s, TeamName: func(_ context.Context, id string) string { return map[string]string{"1": "Application team"}[id] }}
	opened := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	rec := func(kind alertevents.Kind, at time.Duration, team string, detail map[string]any) {
		e := alertevents.Event{Model: "m", Entity: "checkout", Fired: opened, At: opened.Add(at), Kind: kind, Actor: "plugin", Team: team,
			Commitment: "Checkout", ModelName: "shop", Detail: detail, Key: string(kind) + team}
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	rec(alertevents.Fired, 0, "", map[string]any{"severity": "Sev2"})
	rec(alertevents.Posted, time.Second, "1", map[string]any{"teamName": "Gone team"})
	rec(alertevents.Posted, 2*time.Second, "2", map[string]any{"teamName": "Gone team"})
	rec(alertevents.State, 40*time.Second, "", map[string]any{"from": "Degraded", "to": "Unhealthy"})
	rec(alertevents.Resolved, time.Minute, "", map[string]any{"reason": "fixed"})

	q := func(fired time.Time) url.Values {
		return url.Values{"model": {"m"}, "entity": {"Checkout"}, "fired": {strconv.FormatInt(fired.UnixMilli(), 10)}}
	}
	own := answer(t, get(t, tl.HandleTimeline, "/timeline?"+q(opened).Encode()))
	// The alert the History view lists fired again at +30 s, under a time of its own
	history := answer(t, get(t, tl.HandleTimeline, "/timeline?"+q(opened.Add(30*time.Second)).Encode()))
	if len(own.Events) != 5 || len(history.Events) != 5 {
		t.Fatalf("own %d, from the re-fired alert %d events, want 5", len(own.Events), len(history.Events))
	}
	if history.Alert.Commitment != "Checkout" || history.Alert.Model != "shop" || history.Alert.Severity != "Sev2" || history.Alert.Fired != opened.UnixMilli() {
		t.Errorf("facts %+v", history.Alert)
	}
	// The live name wins; a team Grafana doesn't know any more reads by the name kept with the event
	if history.Events[1].TeamName != "Application team" || history.Events[2].TeamName != "Gone team" {
		t.Errorf("team names %q, %q", history.Events[1].TeamName, history.Events[2].TeamName)
	}
	if none := answer(t, get(t, tl.HandleTimeline, "/timeline?"+q(opened.Add(3*time.Hour)).Encode())); len(none.Events) != 0 {
		t.Errorf("an alert after the incident has %d events", len(none.Events))
	}
	if w := get(t, tl.HandleTimeline, "/timeline"); w.Code != http.StatusBadRequest {
		t.Errorf("no alert named: %d", w.Code)
	}

	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	id, _ := s.PutImage(ctx, "dark", b.Bytes())
	w := get(t, tl.HandleImage, "/timeline/image?id="+id)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("ETag") == "" ||
		w.Header().Get("Cache-Control") == "" || !bytes.Equal(w.Body.Bytes(), b.Bytes()) {
		t.Errorf("image: %d %v", w.Code, w.Header())
	}
	if w := get(t, tl.HandleImage, "/timeline/image?id=../x"); w.Code != http.StatusBadRequest {
		t.Errorf("a bad id: %d", w.Code)
	}
	if w := get(t, tl.HandleImage, "/timeline/image?id="+id[:63]+"0"); w.Code != http.StatusNotFound {
		t.Errorf("an unknown id: %d", w.Code)
	}
}

// The Fired event written for an unposted alert and the one of the card posted later (with its image) are one row in the
// alert's timeline.
func TestAPostedCardsFiredEventReplacesTheUnpostedOneInTheTimeline(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	tl := &Timeline{Store: s}
	opened := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	id, _ := s.PutImage(ctx, "dark", b.Bytes())
	for _, img := range []string{"", id, ""} {
		e := alertevents.Event{Model: "m", Entity: "checkout", Fired: opened, At: opened.Add(time.Second), Kind: alertevents.Fired, Actor: "plugin",
			Key: "fired", Image: img, Detail: map[string]any{"state": "Unhealthy"}}
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	a := answer(t, get(t, tl.HandleTimeline, "/timeline?model=m&entity=checkout&fired="+strconv.FormatInt(opened.UnixMilli(), 10)))
	if len(a.Events) != 1 || a.Events[0].Image != id {
		t.Fatalf("events %+v", a.Events)
	}
}
