package azurehm

import (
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
)

func TestEntityHistoryIsCachedAndShared(t *testing.T) {
	now := time.Date(2026, 10, 21, 8, 0, 30, 0, time.UTC)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getHistory") {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		time.Sleep(20 * time.Millisecond) // concurrent readers overlap
		_ = json.NewEncoder(w).Encode(map[string]any{"history": []healthmodels.Transition{
			{OccurredAt: now.Add(-2 * time.Hour), PreviousState: "Healthy", NewState: "Degraded"}}})
	}))
	t.Cleanup(srv.Close)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }
	read := func(entity string, to time.Time) {
		t.Helper()
		if _, ch, end, err := svc.EntityHistory(t.Context(), testModel, entity, to.Add(-24*time.Hour), to); err != nil || len(ch) != 1 || end != "Degraded" {
			t.Errorf("%s: %d changes, end %q, %v", entity, len(ch), end, err)
		}
	}

	// Five readers at once share one call
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() { defer wg.Done(); read("web-app", now) }()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("calls = %d, want 1", n)
	}
	// Within the TTL and the same minute, or a second later: from the cache; another entity is another read
	now = now.Add(10 * time.Second)
	read("web-app", now)
	if n := calls.Load(); n != 1 {
		t.Errorf("calls within the TTL = %d, want 1", n)
	}
	read("orders-db", now)
	if n := calls.Load(); n != 2 {
		t.Errorf("another entity: calls = %d, want 2", n)
	}
	// After the TTL it is read again
	now = now.Add(entityHistoryTTL + time.Second)
	read("web-app", now)
	if n := calls.Load(); n != 3 {
		t.Errorf("calls after the TTL = %d, want 3", n)
	}
}
