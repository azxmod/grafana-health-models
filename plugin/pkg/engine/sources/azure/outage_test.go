package azurehm

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// outageARM is an Azure Resource Graph that has one fired alert, or fails (503) when down is set.
type outageARM struct {
	down     atomic.Bool
	requests atomic.Int32
}

func outageService(t *testing.T) (*Service, *outageARM, *time.Time) {
	f := &outageARM{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if f.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"alert-1","fired":"2026-11-24T10:00:00Z","entityName":"web","state":"New","condition":"Fired","modelId":"m"}]}`))
	}))
	t.Cleanup(srv.Close)
	s := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	return s, f, &now
}

var since = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

// An alert rule's read while Azure fails is an error the rule alerts on (or keeps its alerts for), never an empty list
// that would resolve them; it goes to Azure even while the breaker is open.
func TestRuleReadDuringAnOutageIsAnErrorNotNoAlerts(t *testing.T) {
	s, f, _ := outageService(t)
	rule := healthmodels.AsRuleRead(t.Context())
	if got, err := s.FiredAlerts(rule, since); err != nil || len(got) != 1 {
		t.Fatalf("before: %v, %v", got, err)
	}
	f.down.Store(true)
	for range 4 { // the breaker opens on the rule's own failures too
		got, err := s.FiredAlerts(rule, since)
		if err == nil || got != nil {
			t.Fatalf("during the outage: %v, %v; want an error and no list", got, err)
		}
	}
	if !s.unreachable() {
		t.Fatal("the breaker should be open")
	}
	before := f.requests.Load()
	if _, err := s.FiredAlerts(rule, since); err == nil || f.requests.Load() != before+1 {
		t.Errorf("rule read while open: %v after %d requests; want Azure asked", err, f.requests.Load()-before)
	}
	f.down.Store(false)
	if got, err := s.FiredAlerts(rule, since); err != nil || len(got) != 1 {
		t.Errorf("after the outage: %v, %v", got, err)
	}
}
