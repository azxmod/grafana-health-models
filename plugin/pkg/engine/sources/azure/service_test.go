package azurehm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

const testModel = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/hm-test"

// fakeSignalAPI serves one point per minute, newest first, in pages of pageSize, and enforces
// the real API's rule that nextMarker must not be combined with startAt/endAt.
type fakeSignalAPI struct {
	t        *testing.T
	pageSize int
	requests atomic.Int32
	mu       sync.Mutex
	markers  map[string][]healthmodels.SignalPoint
}

func (f *fakeSignalAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.requests.Add(1)
	if !strings.HasSuffix(r.URL.Path, "/getSignalHistory") {
		http.NotFound(w, r)
		return
	}
	var req map[string]any
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.t.Errorf("bad body: %v", err)
	}
	var remaining []healthmodels.SignalPoint
	if marker, ok := req["nextMarker"].(string); ok {
		if _, hasStart := req["startAt"]; hasStart {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":"InvalidNextMarker","message":"The nextMarker field cannot be combined with startAt or endAt."}}`))
			return
		}
		f.mu.Lock()
		remaining = f.markers[marker]
		f.mu.Unlock()
	} else {
		start, _ := time.Parse(time.RFC3339Nano, req["startAt"].(string))
		end, _ := time.Parse(time.RFC3339Nano, req["endAt"].(string))
		for ts := end.Truncate(time.Minute); !ts.Before(start); ts = ts.Add(-time.Minute) {
			v := float64(ts.Minute())
			remaining = append(remaining, healthmodels.SignalPoint{OccurredAt: ts, HealthState: "Healthy", Value: &v})
		}
	}
	page := remaining
	resp := signalHistoryResponse{}
	if len(page) > f.pageSize {
		page = remaining[:f.pageSize]
		marker := page[len(page)-1].OccurredAt.Format(time.RFC3339Nano)
		f.mu.Lock()
		f.markers[marker] = remaining[f.pageSize:]
		f.mu.Unlock()
		resp.NextMarker = marker
	}
	resp.History = page
	_ = json.NewEncoder(w).Encode(resp)
}

func newTestService(t *testing.T, pageSize int, now time.Time) (*Service, *fakeSignalAPI) {
	api := &fakeSignalAPI{t: t, pageSize: pageSize, markers: map[string][]healthmodels.SignalPoint{}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }
	svc.SetSettled(&healthmodels.MemorySettled{})
	return svc, api
}

func TestSignalHistoryPagesAcrossWindows(t *testing.T) {
	now := time.Date(2026, 10, 20, 22, 0, 0, 0, time.UTC)
	svc, api := newTestService(t, 100, now) // 12h window = 720 points = 8 pages
	from := now.Add(-3 * 24 * time.Hour)

	points, stats, err := svc.SignalHistory(context.Background(), testModel, "entity-a", "signal-a", from, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := 3*24*60 + 1; len(points) != want {
		t.Fatalf("got %d points, want %d", len(points), want)
	}
	for i := 1; i < len(points); i++ {
		if !points[i].OccurredAt.After(points[i-1].OccurredAt) {
			t.Fatalf("points not strictly ascending at %d", i)
		}
	}
	if !points[0].OccurredAt.Equal(from) || !points[len(points)-1].OccurredAt.Equal(now) {
		t.Fatalf("range %s..%s, want %s..%s", points[0].OccurredAt, points[len(points)-1].OccurredAt, from, now)
	}
	// 3 days from 22:00 touch 7 aligned 12h windows (the first starts at 12:00 the day before).
	if stats.Windows != 7 || stats.Truncated {
		t.Fatalf("stats = %+v", stats)
	}

	// Second call: every window that ended before now-Settle is served from the cache.
	before := api.requests.Load()
	_, stats, err = svc.SignalHistory(context.Background(), testModel, "entity-a", "signal-a", from, now)
	if err != nil {
		t.Fatal(err)
	}
	if stats.CacheHits != stats.Windows-1 {
		t.Fatalf("cache hits = %d, want %d", stats.CacheHits, stats.Windows-1)
	}
	// The open window 12:00–22:00 holds 601 points: 7 pages of 100.
	if fetched := api.requests.Load() - before; fetched != 7 {
		t.Fatalf("second call made %d requests, want 7 (one open window)", fetched)
	}
}

func TestSignalHistoryRejectsUnsafeInput(t *testing.T) {
	svc, api := newTestService(t, 100, time.Now())
	cases := []struct{ model, entity, signal string }{
		{"/subscriptions/x/resourceGroups/rg/providers/Microsoft.Compute/virtualMachines/vm", "e1", "s1"},
		{testModel, "../../other", "s1"},
		{testModel, "e1", "a?b"},
	}
	for _, c := range cases {
		if _, _, err := svc.SignalHistory(context.Background(), c.model, c.entity, c.signal, time.Now().Add(-time.Hour), time.Now()); err == nil {
			t.Errorf("expected error for %+v", c)
		}
	}
	if api.requests.Load() != 0 {
		t.Fatal("invalid input must not reach the API")
	}
}

func TestSignalHistoryClampsToRetention(t *testing.T) {
	now := time.Date(2026, 10, 20, 22, 0, 0, 0, time.UTC)
	svc, _ := newTestService(t, 1000, now)
	points, _, err := svc.SignalHistory(context.Background(), testModel, "entity-a", "signal-a", now.Add(-40*24*time.Hour), now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	earliest := now.Add(-Retention)
	if points[0].OccurredAt.Before(earliest) || points[len(points)-1].OccurredAt.After(now) {
		t.Fatalf("range %s..%s outside retention %s..%s", points[0].OccurredAt, points[len(points)-1].OccurredAt, earliest, now)
	}
}

func TestDownsample(t *testing.T) {
	base := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	val := func(v float64) *float64 { return &v }
	points := []healthmodels.SignalPoint{
		{OccurredAt: base, HealthState: "Healthy", Value: val(1)},
		{OccurredAt: base.Add(time.Minute), HealthState: "Degraded", Value: val(3)},
		{OccurredAt: base.Add(2 * time.Minute), HealthState: "Healthy", Value: nil},
		{OccurredAt: base.Add(10 * time.Minute), HealthState: "Unknown", Value: val(5)},
	}
	cases := map[states.Aggregation]float64{states.AggAvg: 2, states.AggMin: 1, states.AggMax: 3, states.AggLast: 3}
	for agg, want := range cases {
		out := states.Downsample(points, 5*time.Minute, agg)
		if len(out) != 2 {
			t.Fatalf("%s: got %d buckets", agg, len(out))
		}
		if *out[0].Value != want {
			t.Errorf("%s: bucket value %v, want %v", agg, *out[0].Value, want)
		}
		if out[0].HealthState != "Degraded" {
			t.Errorf("%s: bucket state %s, want worst-of Degraded", agg, out[0].HealthState)
		}
		if !out[1].OccurredAt.Equal(base.Add(10*time.Minute)) || *out[1].Value != 5 {
			t.Errorf("%s: second bucket %+v", agg, out[1])
		}
	}
}

func TestBucketSize(t *testing.T) {
	from := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	to := from.Add(7 * 24 * time.Hour)
	if b := states.BucketSize(from, to, time.Minute, 1000, 500); b != 0 {
		t.Fatalf("no downsampling expected below maxDataPoints, got %s", b)
	}
	if b := states.BucketSize(from, to, time.Minute, 1000, 10080); b != 10*time.Minute+5*time.Second {
		t.Fatalf("bucket = %s", b)
	}
}

// getHistory can return the last change before startAt; it must set the start state, not count as a change in range.
func TestEntityHistoryUsesEarlierChangeAsStartState(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 0, 0, time.UTC)
	transitions := []healthmodels.Transition{
		{OccurredAt: now.Add(-2 * time.Hour), PreviousState: "Healthy", NewState: "Degraded"},
		{OccurredAt: now.Add(-6 * 24 * time.Hour), PreviousState: "Unknown", NewState: "Healthy"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getHistory") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"history": transitions})
	}))
	t.Cleanup(srv.Close)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }

	start, changes, end, err := svc.EntityHistory(context.Background(), testModel, "orders-db", now.Add(-24*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if start != "Healthy" || len(changes) != 1 || end != "Degraded" {
		t.Errorf("got start=%s changes=%d end=%s, want Healthy, 1, Degraded", start, len(changes), end)
	}

	now = now.Add(2 * time.Minute) // past the cache
	transitions = transitions[1:]  // only the earlier change: the state held for the whole range
	start, changes, end, err = svc.EntityHistory(context.Background(), testModel, "orders-db", now.Add(-24*time.Hour), now)
	if err != nil || start != "Healthy" || len(changes) != 0 || end != "Healthy" {
		t.Errorf("got start=%s changes=%d end=%s err=%v, want Healthy, 0, Healthy", start, len(changes), end, err)
	}
}

func TestOwns(t *testing.T) {
	s := &Service{}
	// Every ARM path is Azure's, malformed ones too (ValidateModelID rejects them); a custom model's isn't
	for id, want := range map[string]bool{
		testModel: true, "/subscriptions/x/../y": true,
		"/subscriptions/00000000-0000-0000-0000-000000000000/providers/Microsoft.AlertsManagement/alerts/a": true,
		"custom/shop": false, "shop": false, "": false,
	} {
		if s.Owns(id) != want {
			t.Errorf("Owns(%q) = %v", id, !want)
		}
	}
}
