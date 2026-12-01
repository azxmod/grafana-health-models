package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/monitor/armmonitor"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const replayWorkspace = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/Microsoft.OperationalInsights/workspaces/log"

func TestReplayPoints(t *testing.T) {
	from := time.Date(2026, 11, 1, 10, 2, 0, 0, time.UTC)
	for _, span := range []time.Duration{time.Hour, 6 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour} {
		pts := replayPoints(from, from.Add(span), 5*time.Minute)
		if len(pts) < 2 || len(pts) > maxReplayPoints {
			t.Errorf("%v: %d points; want 2..%d", span, len(pts), maxReplayPoints)
			continue
		}
		step := pts[1].Sub(pts[0])
		if step%(5*time.Minute) != 0 {
			t.Errorf("%v: step %v isn't a multiple of the window", span, step)
		}
		for i, p := range pts {
			if p.UnixNano()%int64(step) != 0 || p.Before(from) || p.After(from.Add(span)) || i > 0 && p.Sub(pts[i-1]) != step {
				t.Errorf("%v: point %v isn't aligned inside the range", span, p)
			}
		}
	}
	// A short range keeps the signal's own window as the step
	if pts := replayPoints(from, from.Add(time.Hour), 5*time.Minute); len(pts) != 12 || pts[0].Minute() != 5 {
		t.Errorf("1 h = %v", pts)
	}
}

func TestReplayQuery(t *testing.T) {
	at := time.Date(2026, 11, 1, 18, 34, 13, 0, time.UTC)
	got := replayQuery("T | summarize n = count()", at)
	if got != "set query_now = datetime(2026-11-01T18:34:13Z); T | summarize n = count()" {
		t.Errorf("replayQuery = %q", got)
	}
}

type logsBody struct{ Query, Timespan string }

// fakeLogs answers each replayed point with the minute of its query_now as the value.
type fakeLogs struct {
	mu       sync.Mutex
	bodies   []logsBody
	inflight atomic.Int32
	peak     atomic.Int32
	calls    atomic.Int32
	fail     func(n int, query string) int // an HTTP status, 0 for 200
}

func (f *fakeLogs) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(f.calls.Add(1))
		cur := f.inflight.Add(1)
		for p := f.peak.Load(); cur > p && !f.peak.CompareAndSwap(p, cur); p = f.peak.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		f.inflight.Add(-1)
		var b logsBody
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.bodies = append(f.bodies, b)
		f.mu.Unlock()
		if f.fail != nil {
			if st := f.fail(n, b.Query); st == http.StatusTooManyRequests {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(st)
				return
			} else if st != 0 {
				w.WriteHeader(st)
				_, _ = w.Write([]byte(`{"error": {"code": "x", "message": "boom"}}`))
				return
			}
		}
		i := strings.Index(b.Query, "datetime(")
		at, _ := time.Parse("2006-01-02T15:04:05Z", b.Query[i+9:i+29])
		_, _ = w.Write([]byte(`{"tables": [{"name": "PrimaryResult", "columns": [{"name": "failed", "type": "long"}], "rows": [[` + itoa(at.Minute()) + `]]}]}`))
	})
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func replayService(t *testing.T, f *fakeLogs, now time.Time) (*Service, healthmodels.Entity, healthmodels.Signal) {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()).WithLogs(srv.URL, srv.Client()))
	svc.now = func() time.Time { return now }
	svc.SetSettled(&healthmodels.MemorySettled{})
	e := entityWith(t, `{"azureLogAnalytics": {"logAnalyticsWorkspaceResourceId": "`+replayWorkspace+`"}}`)
	e.Name = "storage"
	sig := healthmodels.Signal{Name: "failed-reads", SignalKind: "LogAnalyticsQuery", SignalQuery: healthmodels.SignalQuery{
		QueryText: "StorageBlobLogs | where TimeGenerated > ago(5m) | summarize failed = count()", ValueColumnName: "failed", TimeGrain: "PT5M"}}
	return svc, e, sig
}

func TestReplayRunsTheUnchangedQueryPerPoint(t *testing.T) {
	f := &fakeLogs{}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Times) != 13 || series.Per != "" {
		t.Fatalf("series %+v; want 13 points, the signal's own window", series)
	}
	for i, v := range series.Values {
		if v != float64(i*5%60) {
			t.Errorf("point %d = %v; want the minute of its time", i, v)
		}
	}
	const prefix = "set query_now = datetime("
	for _, b := range f.bodies {
		if !strings.HasPrefix(b.Query, prefix+"2026-11-01T") || !strings.HasSuffix(b.Query, "); "+sig.QueryText) {
			t.Fatalf("query %q isn't the signal's query behind set query_now", b.Query)
		}
		// the window ends at the point and is the signal's 5 minutes long
		at := b.Query[len(prefix) : len(prefix)+20]
		span := strings.Split(b.Timespan, "/")
		start, _ := time.Parse(time.RFC3339, span[0])
		end, _ := time.Parse(time.RFC3339, span[1])
		if end.Format(time.RFC3339) != at || end.Sub(start) != 5*time.Minute {
			t.Errorf("timespan %s for query_now %s", b.Timespan, at)
		}
	}
	if p := f.peak.Load(); p > replayConcurrency || p < 2 {
		t.Errorf("peak concurrency %d; want 2..%d", p, replayConcurrency)
	}

	// The same chart again: every point is old, so none is asked for again
	before := f.calls.Load()
	if _, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != before {
		t.Errorf("%d new requests for cached points", f.calls.Load()-before)
	}
}

func TestReplayDoesNotCacheRecentPointsOrReplayTheFuture(t *testing.T) {
	f := &fakeLogs{}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(30*time.Minute)) // points 10:00..10:30; after 10:15 are recent
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(2*time.Hour), 0)
	if err != nil || len(series.Times) != 7 {
		t.Fatalf("%+v, %v; want 7 points up to now", series, err)
	}
	f.calls.Store(0)
	if _, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(2*time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	if n := f.calls.Load(); n != 3 { // 10:20, 10:25, 10:30
		t.Errorf("%d requests the second time; want the 3 recent points", n)
	}
}

func TestReplayFailedPointIsAGap(t *testing.T) {
	f := &fakeLogs{fail: func(_ int, q string) int {
		if strings.Contains(q, "T10:10:00Z") {
			return http.StatusInternalServerError
		}
		return 0
	}}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(20*time.Minute), 0)
	if err != nil || len(series.Values) != 5 {
		t.Fatalf("%+v, %v", series, err)
	}
	if !math.IsNaN(series.Values[2]) || series.Values[1] != 5 || series.Values[3] != 15 {
		t.Errorf("values %v; want a gap at 10:10 and the others as they are", series.Values)
	}
}

func TestReplayRetriesTooManyRequests(t *testing.T) {
	f := &fakeLogs{fail: func(n int, _ string) int {
		if n == 1 {
			return http.StatusTooManyRequests
		}
		return 0
	}}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	start := time.Now()
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(5*time.Minute), 0)
	if err != nil || len(series.Values) != 2 || math.IsNaN(series.Values[0]) || math.IsNaN(series.Values[1]) {
		t.Fatalf("%+v, %v; want both points after the retry", series, err)
	}
	if time.Since(start) < time.Second {
		t.Error("the retry didn't wait for Retry-After")
	}
}

// Every point failing, no sign-in, PromQL and external signals: the recorded values, named so; none: the note.
func TestRecordedValuesFallback(t *testing.T) {
	f := &fakeLogs{fail: func(int, string) int { return http.StatusInternalServerError }}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	v := 2.0
	var askedEntity, askedSignal string
	svc.history = func(_ context.Context, _, entity, signal string, _, _ time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
		askedEntity, askedSignal = entity, signal
		return []healthmodels.SignalPoint{{OccurredAt: from, Value: &v}, {OccurredAt: from.Add(time.Minute)}, {OccurredAt: from.Add(2 * time.Minute), Value: &v}}, healthmodels.Stats{}, nil
	}
	check := func(name string, e healthmodels.Entity, sig healthmodels.Signal, svc *Service) {
		t.Helper()
		series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
		if err != nil || len(series.Values) != 2 || series.Per != "recorded by the health model" {
			t.Errorf("%s: %+v, %v; want the two recorded numbers", name, series, err)
		}
	}
	check("all points failed", e, sig, svc)
	if askedEntity != "storage" || askedSignal != "failed-reads" {
		t.Errorf("history of %s/%s", askedEntity, askedSignal)
	}

	noLogs := NewService(azure.NewTestClient("http://unused", http.DefaultClient))
	noLogs.history = svc.history
	check("no Log Analytics sign-in", e, sig, noLogs)

	prom := entityWith(t, `{"azureMonitorWorkspace": {"azureMonitorWorkspaceResourceId": "/subscriptions/s/resourceGroups/r/providers/Microsoft.Monitor/accounts/a"}}`)
	promSig := healthmodels.Signal{SignalKind: "PrometheusMetricsQuery", SignalQuery: healthmodels.SignalQuery{QueryText: "up"}}
	check("promql", prom, promSig, noLogs)
	check("external", e, healthmodels.Signal{SignalKind: "External"}, noLogs)

	noLogs.history = func(context.Context, string, string, string, time.Time, time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
		return nil, healthmodels.Stats{}, nil
	}
	_, err := noLogs.SignalData(context.Background(), "m", prom, promSig, from, from.Add(time.Hour), 0)
	var nc healthmodels.NotChartedError
	if !errors.As(err, &nc) || !strings.Contains(nc.Note, "Prometheus") || !strings.Contains(nc.Note, "recorded no values") {
		t.Errorf("no recorded values: %v; want the note", err)
	}
}

func TestMetricFailureFallsBackToRecorded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	v := 7.0
	svc.history = func(context.Context, string, string, string, time.Time, time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
		return []healthmodels.SignalPoint{{OccurredAt: time.Now(), Value: &v}}, healthmodels.Stats{}, nil
	}
	e, sig := metricSignal(t, "Total", "PT5M")
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
	if err != nil || len(series.Values) != 1 || series.Per != "recorded by the health model" {
		t.Errorf("%+v, %v", series, err)
	}
}

// ts is a series of {minute, total, count} buckets; its average is total / count, minimum total / 10, maximum total.
func ts(points ...[3]float64) *armmonitor.TimeSeriesElement {
	el := &armmonitor.TimeSeriesElement{}
	for _, p := range points {
		at := time.Date(2026, 11, 1, 10, int(p[0]), 0, 0, time.UTC)
		tot, cnt, avg := p[1], p[2], p[1]/p[2]
		mn, mx := p[1]/10, p[1]
		el.Data = append(el.Data, &armmonitor.MetricValue{TimeStamp: &at, Total: &tot, Count: &cnt, Average: &avg, Minimum: &mn, Maximum: &mx})
	}
	return el
}

func TestCombineSeriesIsExactPerAggregation(t *testing.T) {
	a := ts([3]float64{0, 30, 3}, [3]float64{5, 10, 1})
	b := ts([3]float64{0, 10, 1})
	for agg, want := range map[string][]float64{
		"total":   {40, 10},
		"count":   {4, 1},
		"minimum": {1, 1},   // the smaller of 3 and 1
		"maximum": {30, 10}, // the larger of 30 and 10
		"average": {10, 10}, // (30 + 10) / (3 + 1)
	} {
		_, got, err := combineSeries([]*armmonitor.TimeSeriesElement{a, b}, agg)
		if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("%s = %v, %v; want %v", agg, got, err, want)
		}
	}
	// Unequal counts: the average is weighted, not the mean of the averages (30 and 10)
	if _, got, _ := combineSeries([]*armmonitor.TimeSeriesElement{ts([3]float64{0, 60, 2}), ts([3]float64{0, 10, 1})}, "average"); got[0] != 70.0/3 {
		t.Errorf("weighted average %v; want 70/3", got)
	}
	// Several series without totals and counts can't be averaged exactly; one series has its own average
	noTC := &armmonitor.TimeSeriesElement{Data: []*armmonitor.MetricValue{{TimeStamp: a.Data[0].TimeStamp, Average: ptr(1.0)}}}
	if _, _, err := combineSeries([]*armmonitor.TimeSeriesElement{noTC, b}, "average"); !errors.Is(err, errNoExact) {
		t.Errorf("err = %v; want errNoExact", err)
	}
	if _, got, err := combineSeries([]*armmonitor.TimeSeriesElement{noTC}, "average"); err != nil || got[0] != 1 {
		t.Errorf("single series %v, %v", got, err)
	}
}

// The metrics API is asked for what the combination needs, and the chart uses it.
func TestMetricRequestsTotalAndCountForAnAverage(t *testing.T) {
	var agg string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agg = r.URL.Query().Get("aggregation")
		_, _ = w.Write([]byte(`{"value": [{"id": "x", "name": {"value": "M"}, "timeseries": [
			{"data": [{"timeStamp": "2026-11-01T10:00:00Z", "total": 60, "count": 2, "average": 30}]},
			{"data": [{"timeStamp": "2026-11-01T10:00:00Z", "total": 10, "count": 1, "average": 10}]}]}]}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	e, sig := metricSignal(t, "Average", "PT15M")
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
	if agg != "Average,Total,Count" || err != nil || len(series.Values) != 1 || series.Values[0] != 70.0/3 {
		t.Errorf("aggregation %q: %+v, %v", agg, series, err)
	}
}
