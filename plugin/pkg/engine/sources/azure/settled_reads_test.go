package azurehm

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A day's resource health events are read once: the second read of the same range is answered by the store, whatever
// the range's ends are.
func TestResourceHealthEventsOfSettledDaysAreNotAskedAgain(t *testing.T) {
	const resource = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/Microsoft.Sql/servers/sql/databases/orders"
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"value": [
			{"properties": {"title": "Upgrade", "occuredTime": "2026-10-15T05:37:43Z"}},
			{"properties": {"title": "Down", "occuredTime": "2026-10-15T05:30:00Z"}},
			{"properties": {"title": "Old", "occuredTime": "2026-10-10T08:00:00Z"}}
		]}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	store := &healthmodels.MemorySettled{}
	svc.SetSettled(store)
	svc.now = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC) }

	from, to := time.Date(2026, 10, 14, 7, 0, 0, 0, time.UTC), time.Date(2026, 10, 16, 3, 0, 0, 0, time.UTC)
	for i := range 2 {
		events, err := svc.ResourceHealthEvents(t.Context(), resource, from, to)
		if err != nil || len(events) != 2 || events[0].Properties.Title != "Upgrade" {
			t.Fatalf("read %d: %+v, %v", i, events, err)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("%d calls for two reads, want 1", n)
	}
	// A longer range asks again, once, for the days it lacks
	if _, err := svc.ResourceHealthEvents(t.Context(), resource, from.Add(-48*time.Hour), to); err != nil || calls.Load() != 2 {
		t.Errorf("a longer range: %v, %d calls, want 2", err, calls.Load())
	}
}

// The notes of days that settled are kept; the live edge is read again, and a read that failed stores nothing.
func TestAnnotationsOfSettledDaysAreNotAskedAgain(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	inner := fakeAnnotationsAPI(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getDataAnnotations") {
			calls.Add(1)
			if fail.Load() {
				w.WriteHeader(http.StatusForbidden)
				return
			}
		}
		inner.ServeHTTP(w, r)
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	store := &healthmodels.MemorySettled{}
	svc.SetSettled(store)
	now := time.Date(2026, 5, 5, 0, 0, 30, 0, time.UTC)
	svc.now = func() time.Time { return now }
	from := now.Add(-72 * time.Hour)

	fail.Store(true)
	if _, err := svc.Annotations(t.Context(), testModel, "web", from, now); err == nil {
		t.Fatal("a refused read should fail")
	}
	if store.Puts != 0 {
		t.Fatalf("a failed read stored %d times", store.Puts)
	}
	fail.Store(false)
	now = now.Add(5 * time.Minute) // past the whole-read reuse
	first, err := svc.Annotations(t.Context(), testModel, "web", from, now)
	if err != nil {
		t.Fatal(err)
	}
	cold := calls.Load()
	now = now.Add(5 * time.Minute)
	second, err := svc.Annotations(t.Context(), testModel, "web", from.Add(10*time.Minute), now)
	if err != nil || len(second) != len(first) {
		t.Fatalf("warm read: %d notes, %v; want the same %d", len(second), err, len(first))
	}
	// Only the day that holds now is asked for (two pages of web's notes at most); the settled days came from the store
	if warm := calls.Load() - cold; warm > cold-1 {
		t.Errorf("warm read made %d calls after a cold read of %d", warm, cold)
	}
	if store.Windows(healthmodels.SettledKey{Source: sourceName, Model: testModel, Entity: "web", Kind: healthmodels.SettledAnnotations}) < 3 {
		t.Errorf("the settled days weren't stored")
	}
}

// A read whose end is in the past still stores whole days: a later read of a longer range sees the notes the first one's
// end would have cut.
func TestAnnotationsWithAPastEndStoreWholeDays(t *testing.T) {
	inner := fakeAnnotationsAPI(t)
	srv := httptest.NewServer(inner)
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.SetSettled(&healthmodels.MemorySettled{})
	now := time.Date(2026, 5, 6, 12, 0, 30, 0, time.UTC)
	svc.now = func() time.Time { return now }
	// the notes are on May 4 at 01:00, 03:15 and 14:30; the first read ends at 02:00 that day
	early, err := svc.Annotations(t.Context(), testModel, "web", time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC), time.Date(2026, 5, 4, 2, 0, 0, 0, time.UTC))
	if err != nil || len(early) != 1 {
		t.Fatalf("early read: %d notes, %v; want the 01:00 one", len(early), err)
	}
	now = now.Add(time.Hour)
	all, err := svc.Annotations(t.Context(), testModel, "web", time.Date(2026, 5, 3, 0, 0, 0, 0, time.UTC), now)
	if err != nil || len(all) != 3 {
		t.Fatalf("later read: %d notes, %v; want all 3 of the day", len(all), err)
	}
}
