package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

type fakeRecorded struct {
	ok      bool
	err     error
	through time.Time // zero: far in the future (the record is current)
	froms   []time.Time
}

func (f *fakeRecorded) RecordedEntityHistory(_ context.Context, _, _ string, from, _ time.Time) (healthmodels.Recorded, error) {
	f.froms = append(f.froms, from)
	through := f.through
	if through.IsZero() {
		through = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return healthmodels.Recorded{Start: "Degraded", Transitions: []healthmodels.Transition{{OccurredAt: from.Add(time.Hour), NewState: "Unhealthy"}}, End: "Unhealthy",
		OK: f.ok && f.err == nil, First: from.Add(-time.Hour), Through: through}, f.err
}

func recordedFixture(t *testing.T, now time.Time) (*Service, *fakeRecorded, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getHistory") {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"history": []healthmodels.Transition{
			{OccurredAt: now.Add(-2 * time.Minute), PreviousState: "Healthy", NewState: "Degraded"}}})
	}))
	t.Cleanup(srv.Close)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }
	rec := &fakeRecorded{ok: true}
	svc.SetRecordedHistory(rec)
	return svc, rec, &calls
}

// The plugin's record answers when it covers the range; otherwise (not covered, or failing) Azure does. A range
// beyond Azure's retention is tried again from what Azure has.
func TestEntityHistoryReadsTheRecordFirst(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 30, 0, time.UTC)
	svc, rec, calls := recordedFixture(t, now)
	from := now.Add(-24 * time.Hour)

	if start, tr, end, err := svc.EntityHistory(t.Context(), testModel, "web", from, now); err != nil || start != "Degraded" || len(tr) != 1 || end != "Unhealthy" || calls.Load() != 0 {
		t.Fatalf("covered: %s %v %s %v, Azure called %d times", start, tr, end, err, calls.Load())
	}
	rec.ok = false
	if _, _, end, err := svc.EntityHistory(t.Context(), testModel, "web", from, now); err != nil || end != "Degraded" || calls.Load() != 1 {
		t.Fatalf("not covered: end %q, %v, Azure called %d times", end, err, calls.Load())
	}
	rec.err = errors.New("the app is down")
	if _, _, end, err := svc.EntityHistory(t.Context(), testModel, "web-db", from, now); err != nil || end != "Degraded" || calls.Load() != 2 {
		t.Fatalf("failing: end %q, %v, Azure called %d times", end, err, calls.Load())
	}

	// 90 days: asked from there first, then from what Azure keeps
	rec.err, rec.ok, rec.froms = nil, false, nil
	_, _, _, _ = svc.EntityHistory(t.Context(), testModel, "web-api", now.Add(-90*24*time.Hour), now)
	if len(rec.froms) != 2 || !rec.froms[0].Equal(now.Add(-90*24*time.Hour)) || !rec.froms[1].After(now.Add(-30*24*time.Hour-time.Minute)) {
		t.Errorf("the record was asked from %v", rec.froms)
	}
}

// The poll confirms the record each minute, so a record confirmed a minute ago answers for now; one that is further
// behind (a poll that is late or stopped) gets Azure's tail, so an episode that began meanwhile is not missing.
func TestEntityHistoryAddsAzureTailAfterTheRecord(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 30, 0, time.UTC)
	svc, rec, calls := recordedFixture(t, now)
	from := now.Add(-24 * time.Hour)
	rec.through = now.Add(-time.Minute)
	if _, _, _, err := svc.EntityHistory(t.Context(), testModel, "web-poll", from, now); err != nil || calls.Load() != 0 {
		t.Fatalf("a record confirmed a minute ago: %v, Azure called %d times", err, calls.Load())
	}
	rec.through = now.Add(-3 * time.Minute)
	start, tr, end, err := svc.EntityHistory(t.Context(), testModel, "web", from, now)
	if err != nil || calls.Load() != 1 || start != "Degraded" || end != "Degraded" {
		t.Fatalf("%s %v %s %v, Azure called %d times", start, tr, end, err, calls.Load())
	}
	// the record's transition (from + 1 h, before the tail) and Azure's, two minutes ago
	if len(tr) != 2 || tr[0].NewState != "Unhealthy" || tr[1].NewState != "Degraded" || !tr[1].OccurredAt.Equal(now.Add(-2*time.Minute)) {
		t.Fatalf("transitions = %v", tr)
	}
	// a range within the tail is read from Azure whole
	if _, _, _, err := svc.EntityHistory(t.Context(), testModel, "web-db", now.Add(-4*time.Minute), now); err != nil || calls.Load() != 2 {
		t.Fatalf("a range within the tail: %v, Azure called %d times", err, calls.Load())
	}
	// and a range that ended before the record's confirmation needs no call
	if _, _, _, err := svc.EntityHistory(t.Context(), testModel, "web-api", from, now.Add(-2*time.Minute)); err != nil || calls.Load() != 2 {
		t.Fatalf("a range inside the record: %v, Azure called %d times", err, calls.Load())
	}
}

// How far back the views have history follows the record when it goes further than Azure.
func TestRetentionFollowsTheRecord(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 30, 0, time.UTC)
	svc, rec, _ := recordedFixture(t, now)
	if svc.Retention() != Retention {
		t.Fatalf("retention = %v", svc.Retention())
	}
	_, _, _, _ = svc.EntityHistory(t.Context(), testModel, "web", now.Add(-200*24*time.Hour), now) // First is an hour before the range
	if got := svc.Retention(); got < 200*24*time.Hour {
		t.Errorf("retention = %v, want over 200 days", got)
	}
	_ = rec
}
