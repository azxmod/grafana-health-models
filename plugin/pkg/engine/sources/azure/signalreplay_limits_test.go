package azurehm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A signal without a time grain is evaluated over the query's own time range: no timespan is sent, and 5 minutes is
// only the step between points.
func TestReplayWithoutTimeGrainSendsNoTimespan(t *testing.T) {
	f := &fakeLogs{}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	sig.TimeGrain = ""
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(30*time.Minute), 0)
	if err != nil || len(series.Times) != 7 {
		t.Fatalf("%+v, %v; want 7 points 5 min apart", series, err)
	}
	for _, b := range f.bodies {
		if b.Timespan != "" || !strings.HasPrefix(b.Query, "set query_now = datetime(") {
			t.Errorf("request %+v; want the query with query_now and no timespan", b)
		}
	}
}

// Two charts running at once share the limit, and the same point asked for at once is one request.
func TestReplaySharesTheLimitAndTheFlight(t *testing.T) {
	f := &fakeLogs{}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	other := sig
	other.QueryText += " | extend x = 1"
	var wg sync.WaitGroup
	for _, s := range []healthmodels.Signal{sig, other, sig} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.SignalData(context.Background(), "m", e, s, from, from.Add(time.Hour), 0); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if p := f.peak.Load(); p > replayConcurrency {
		t.Errorf("peak %d; want at most %d across charts", p, replayConcurrency)
	}
	if n := f.calls.Load(); n > 26 {
		t.Errorf("%d requests for 13 points of two queries; the third chart should share", n)
	}
}

// A 4xx other than 429 stops the replay at once, names the error, and isn't sent again for a while.
func TestReplayPermanentFailureStopsAndIsRemembered(t *testing.T) {
	f := &fakeLogs{fail: func(int, string) int { return http.StatusForbidden }}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	svc, e, sig := replayService(t, f, from.Add(24*time.Hour))
	svc.history = func(context.Context, string, string, string, time.Time, time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
		return nil, healthmodels.Stats{}, nil
	}
	_, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(4*time.Hour), 0)
	var nc healthmodels.NotChartedError
	if !errors.As(err, &nc) || !strings.Contains(nc.Note, "403") {
		t.Fatalf("err %v; want the note naming the 403", err)
	}
	if n := f.calls.Load(); n > 2*replayConcurrency {
		t.Errorf("%d requests; want the replay stopped after the first failures", n)
	}
	before := f.calls.Load()
	if _, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(4*time.Hour), 0); err == nil {
		t.Error("the second chart worked")
	}
	if f.calls.Load() != before {
		t.Errorf("%d requests sent again for a query that failed for good", f.calls.Load()-before)
	}
	// After the failure's time the query is tried again
	svc.now = func() time.Time { return from.Add(24*time.Hour + replayFailureTTL + time.Minute) }
	_, _ = svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
	if f.calls.Load() == before {
		t.Error("the failure was remembered for good")
	}
}

func TestPermanentFailure(t *testing.T) {
	for status, want := range map[int]bool{400: true, 403: true, 404: true, 429: false, 408: false, 500: false, 503: false} {
		err := error(&azure.Error{Status: status})
		if got := permanentFailure(err); got != want {
			t.Errorf("%d: %v; want %v", status, got, want)
		}
	}
	if permanentFailure(errors.New("network")) {
		t.Error("a network error is transient")
	}
}

// The error QueryLogs returns for a 4xx is one permanentFailure recognizes.
func TestQueryLogsErrorCarriesTheStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error": {"code": "InsufficientAccessError", "message": "no"}}`))
	}))
	defer srv.Close()
	_, err := azure.NewTestClient("http://x", http.DefaultClient).WithLogs(srv.URL, srv.Client()).QueryLogs(context.Background(), replayWorkspace, "T", time.Time{}, time.Time{})
	if !permanentFailure(err) {
		t.Errorf("err %v isn't recognized as permanent", err)
	}
}

func TestReplayKeySeparatesItsParts(t *testing.T) {
	if replayKey("a", "bc") == replayKey("ab", "c") {
		t.Error("the key doesn't separate its parts")
	}
}

func TestLogsValueTakesTheNamedColumnElseTheFirst(t *testing.T) {
	tbl := azure.LogsTable{Columns: []azure.LogsColumn{{Name: "Name", Type: "string"}, {Name: "n", Type: "long"}},
		Rows: [][]json.RawMessage{{json.RawMessage(`"web"`), json.RawMessage(`7`)}}}
	if v := logsValue(tbl, "n"); v == nil || *v != 7 {
		t.Errorf("named column = %v", v)
	}
	if v := logsValue(tbl, ""); v != nil {
		t.Errorf("first column is a string: got %v, want no value", *v)
	}
	if v := logsValue(tbl, "missing"); v != nil {
		t.Errorf("missing column = %v", *v)
	}
	if v := logsValue(azure.LogsTable{Columns: tbl.Columns}, "n"); v != nil {
		t.Error("no rows is no value")
	}
}

// A single-series average asks for Average alone; with a dimension filter it asks for the parts, and a 400 is asked
// again for the signal's own aggregation.
func TestMetricAggregationRequests(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := r.URL.Query().Get("aggregation")
		asked = append(asked, a)
		if strings.Contains(a, ",") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error": {"code": "BadRequest", "message": "unsupported aggregation"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"value": [{"id": "x", "name": {"value": "M"}, "timeseries": [{"data": [{"timeStamp": "2026-11-01T10:00:00Z", "average": 4}]}]}]}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	e, sig := metricSignal(t, "Average", "PT15M")
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
	if err != nil || len(series.Values) != 1 || series.Values[0] != 4 || strings.Join(asked, "|") != "Average,Total,Count|Average" {
		t.Errorf("with a filter: asked %v, %+v, %v", asked, series, err)
	}

	asked = nil
	sig.DimensionFilter = ""
	if _, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0); err != nil || strings.Join(asked, "|") != "Average" {
		t.Errorf("without a filter: asked %v, %v", asked, err)
	}
}
