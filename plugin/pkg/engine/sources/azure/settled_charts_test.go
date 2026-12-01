package azurehm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A replayed chart keeps its settled points: the second chart, even after a restart (a new Service on the same store),
// asks only for the points near now.
func TestReplayKeepsSettledPointsAndAsksOnlyForTheEdge(t *testing.T) {
	f := &fakeLogs{}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	now := from.Add(2 * time.Hour)
	svc, e, sig := replayService(t, f, now)
	store := &healthmodels.MemorySettled{}
	svc.SetSettled(store)
	first, err := svc.SignalData(t.Context(), "m", e, sig, from, now, 0)
	if err != nil || len(first.Times) != 25 {
		t.Fatalf("first chart: %d points, %v", len(first.Times), err)
	}
	cold := f.calls.Load()
	if cold != 25 {
		t.Fatalf("%d queries for 25 points", cold)
	}
	// Another process: the same store, a new Service
	again, _, _ := replayService(t, f, now)
	again.SetSettled(store)
	second, err := again.SignalData(t.Context(), "m", e, sig, from, now, 0)
	if err != nil || len(second.Times) != 25 {
		t.Fatalf("second chart: %d points, %v", len(second.Times), err)
	}
	// 10:00 to 11:45 is settled (15 min), 11:50, 11:55 and 12:00 are the edge
	if edge := f.calls.Load() - cold; edge != 3 {
		t.Errorf("%d queries the second time, want the 3 points near now", edge)
	}
	for i := range first.Values {
		if first.Values[i] != second.Values[i] {
			t.Errorf("point %d: %v then %v", i, first.Values[i], second.Values[i])
		}
	}
}

// A point with no value near now may be an ingestion delay, so it is not kept; one well settled is.
func TestReplayDoesNotKeepEmptyPointsNearNow(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"tables": [{"name": "PrimaryResult", "columns": [{"name": "failed", "type": "long"}], "rows": []}]}`))
	}))
	defer srv.Close()
	f := &fakeLogs{}
	now := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, now)
	svc.client = azure.NewTestClient(srv.URL, srv.Client()).WithLogs(srv.URL, srv.Client())
	store := &healthmodels.MemorySettled{}
	svc.SetSettled(store)
	// the points an hour before now and a day before: all empty, so the replay fails as a whole
	near, far := now.Add(-65*time.Minute), now.Add(-30*time.Hour)
	_, _ = svc.SignalData(t.Context(), "m", e, sig, near, near.Add(10*time.Minute), 0)
	if n := store.Total(); n != 0 {
		t.Errorf("%d empty points an hour old were kept", n)
	}
	_, _ = svc.SignalData(t.Context(), "m", e, sig, far, far.Add(10*time.Minute), 0)
	if n := store.Total(); n != 3 {
		t.Errorf("%d empty points a day old kept, want the 3 of the range", n)
	}
}

// A metric chart keeps its settled windows: the second read asks the metrics API only for the part that isn't settled,
// as one call, and gives the same series.
func TestMetricChartKeepsSettledWindows(t *testing.T) {
	const resource = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/Microsoft.Storage/storageAccounts/st"
	var calls atomic.Int32
	var spans []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		spans = append(spans, r.URL.Query().Get("timespan"))
		span := strings.Split(r.URL.Query().Get("timespan"), "/")
		start, _ := time.Parse(time.RFC3339, span[0])
		end, _ := time.Parse(time.RFC3339, span[1])
		var data []string
		for ts := start; ts.Before(end); ts = ts.Add(5 * time.Minute) {
			data = append(data, `{"timeStamp": "`+ts.Format(time.RFC3339)+`", "total": 1}`)
		}
		_, _ = w.Write([]byte(`{"value": [{"id": "x", "type": "Microsoft.Insights/metrics", "name": {"value": "Transactions"}, "unit": "Count", "timeseries": [{"data": [` + strings.Join(data, ",") + `]}]}]}`))
	}))
	defer srv.Close()
	now := time.Date(2026, 11, 1, 16, 2, 0, 0, time.UTC)
	newSvc := func(store healthmodels.SettledStore) *Service {
		svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
		svc.now = func() time.Time { return now }
		svc.SetSettled(store)
		return svc
	}
	e := entityWith(t, `{"azureResource": {"azureResourceId": "`+resource+`"}}`)
	sig := healthmodels.Signal{Name: "tx", SignalKind: "AzureResourceMetric", SignalQuery: healthmodels.SignalQuery{
		MetricName: "Transactions", MetricNamespace: "Microsoft.Storage/storageAccounts", AggregationType: "Total", TimeGrain: "PT5M"}}
	e.Properties.SignalGroups.AzureResource.Signals = []healthmodels.Signal{sig}
	store := &healthmodels.MemorySettled{}
	from := now.Add(-20 * time.Hour)

	first, err := newSvc(store).SignalData(context.Background(), "m", e, sig, from, now, 0)
	if err != nil || len(first.Values) == 0 || calls.Load() != 1 {
		t.Fatalf("cold: %d points, %v, %d calls; want one call", len(first.Values), err, calls.Load())
	}
	spans = nil
	second, err := newSvc(store).SignalData(context.Background(), "m", e, sig, from, now, 0)
	if err != nil || len(second.Values) != len(first.Values) || calls.Load() != 2 {
		t.Fatalf("warm: %d points (want %d), %v, %d calls; want one more", len(second.Values), len(first.Values), err, calls.Load())
	}
	if len(spans) != 1 || !strings.HasSuffix(spans[0], "/"+now.Format(time.RFC3339)) {
		t.Errorf("the warm call %v should end at now", spans)
	}
	start, _ := time.Parse(time.RFC3339, strings.Split(spans[0], "/")[0])
	if !start.After(from) {
		t.Errorf("the warm call starts at %v, before the range at %v: the settled windows were asked for again", start, from)
	}
}
