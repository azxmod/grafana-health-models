package azurehm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// TranslateSignal on the recorded test model: one signal of each kind comes from a signal definition.
func TestRecordedSignalQueries(t *testing.T) {
	svc, m := newReplayService(t)
	svc.client.WithLogs("https://api.loganalytics.io", http.DefaultClient)
	ctx := context.Background()
	entities, err := svc.Entities(ctx, modelOf(m))
	if err != nil {
		t.Fatal(err)
	}
	type translated struct {
		Signal string
		Query  SignalQuery
		Reason string
		Chart  healthmodels.SignalDataQuery
	}
	var got []translated
	kinds := map[QueryKind]bool{}
	for i := range entities {
		e := &entities[i]
		if err := svc.WithDefinitions(ctx, modelOf(m), e); err != nil {
			t.Fatal(err)
		}
		for _, s := range e.Properties.SignalGroups.AllSignals() {
			if s.SignalDefinitionName == "" {
				continue
			}
			q, reason := TranslateSignal(e.Properties.SignalGroups, s)
			chart, err := svc.DataQuery(ctx, modelOf(m), *e, s)
			if err != nil {
				t.Fatal(err)
			}
			kinds[q.Kind] = true
			got = append(got, translated{e.Name + "/" + s.Name, q, reason, chart})
		}
	}
	for _, k := range []QueryKind{KindMetric, KindLogs, KindPromQL} {
		if !kinds[k] {
			t.Errorf("no %s signal translated", k)
		}
	}
	golden(t, "signal-queries", got)
}

func TestTranslateSignalReasons(t *testing.T) {
	var g healthmodels.SignalGroups
	for _, s := range []healthmodels.Signal{
		{SignalKind: "AzureResourceMetric", SignalQuery: healthmodels.SignalQuery{MetricName: "Requests"}},
		{SignalKind: "LogAnalyticsQuery", SignalQuery: healthmodels.SignalQuery{QueryText: "T"}},
		{SignalKind: "PrometheusMetricsQuery", SignalQuery: healthmodels.SignalQuery{QueryText: "up"}},
		{SignalKind: "External"},
	} {
		if q, reason := TranslateSignal(g, s); reason == "" || !strings.HasPrefix(reason, "not charted") {
			t.Errorf("%s without its group: %+v, %q; want a not charted reason", s.SignalKind, q, reason)
		}
	}
}

func TestMetricGrain(t *testing.T) {
	for _, c := range []struct {
		signal   string
		span     time.Duration
		interval time.Duration
		want     string
	}{
		{"PT5M", time.Hour, 0, "PT5M"},
		{"", time.Hour, 0, "PT1M"},
		{"PT5M", 30 * 24 * time.Hour, 0, "PT6H"}, // 720 h / 600 = 72 min
		{"PT1M", time.Hour, 20 * time.Minute, "PT30M"},
		{"PT5M", 400 * 24 * time.Hour, 0, "P1D"},
	} {
		got, d := metricGrain(c.signal, c.span, c.interval)
		if got != c.want || d != parseISODuration(c.want) {
			t.Errorf("metricGrain(%q, %v, %v) = %s, %v; want %s", c.signal, c.span, c.interval, got, d, c.want)
		}
	}
}

// A bucket larger than the signal's window scales count-like values to the window, so the thresholds still apply.
func TestWindowScaleAndNote(t *testing.T) {
	if got := windowScale(5*time.Minute, 15*time.Minute); got < 0.333 || got > 0.334 {
		t.Errorf("windowScale(5m, 15m) = %v; want a third", got)
	}
	if windowScale(5*time.Minute, 5*time.Minute) != 1 || windowScale(0, time.Hour) != 1 || windowScale(time.Hour, time.Minute) != 1 {
		t.Error("a bucket that isn't larger than the window, or no window, is not scaled")
	}
	for _, c := range []struct {
		countLike bool
		want      string
	}{{true, "per 5 min, averaged over 15 min buckets"}, {false, "15 min buckets"}} {
		if got := bucketNote(5*time.Minute, 15*time.Minute, c.countLike); got != c.want {
			t.Errorf("bucketNote(countLike %v) = %q; want %q", c.countLike, got, c.want)
		}
	}
	if bucketNote(5*time.Minute, 5*time.Minute, true) != "" {
		t.Error("the signal's own window needs no note")
	}
}

func TestParseISODuration(t *testing.T) {
	for in, want := range map[string]time.Duration{"PT5M": 5 * time.Minute, "PT1H30M": 90 * time.Minute, "P1D": 24 * time.Hour, "PT30S": 30 * time.Second, "": 0, "P1M": 0} {
		if got := parseISODuration(in); got != want {
			t.Errorf("parseISODuration(%q) = %v; want %v", in, got, want)
		}
	}
}

func entityWith(t *testing.T, groups string) healthmodels.Entity {
	t.Helper()
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"properties": {"signalGroups": `+groups+`}}`), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestSignalDataMetric(t *testing.T) {
	const resource = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/Microsoft.Storage/storageAccounts/st"
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path + "?" + r.URL.Query().Encode()
		_, _ = w.Write([]byte(`{"value": [{"id": "x", "type": "Microsoft.Insights/metrics", "name": {"value": "Transactions"}, "unit": "Count",
			"timeseries": [{"data": [{"timeStamp": "2026-11-01T10:00:00Z", "total": 12}, {"timeStamp": "2026-11-01T10:05:00Z"},
			{"timeStamp": "2026-11-01T10:10:00Z", "total": 30}]}]}]}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	e := entityWith(t, `{"azureResource": {"azureResourceId": "`+resource+`"}}`)
	sig := healthmodels.Signal{SignalKind: "AzureResourceMetric", SignalQuery: healthmodels.SignalQuery{
		MetricName: "Transactions", MetricNamespace: "Microsoft.Storage/storageAccounts", AggregationType: "Total", TimeGrain: "PT5M",
		DimensionFilter: "ApiName eq 'GetBlob'"}}
	e.Properties.SignalGroups.AzureResource.Signals = []healthmodels.Signal{sig}
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Values) != 2 || series.Values[0] != 12 || series.Values[1] != 30 || !series.Times[1].Equal(from.Add(10*time.Minute)) {
		t.Errorf("series %+v; want the two points that have a total", series)
	}
	for _, want := range []string{resource + "/providers/Microsoft.Insights/metrics?", "aggregation=Total", "interval=PT5M", "metricnames=Transactions",
		"metricnamespace=Microsoft.Storage%2FstorageAccounts", "timespan=2026-11-01T08%3A00%3A00Z%2F2026-11-01T16%3A00%3A00Z", "%24filter=ApiName+eq+%27GetBlob%27"} {
		if !strings.Contains(got, want) {
			t.Errorf("request %s lacks %s", got, want)
		}
	}
}

func TestLogsWorkspaceIDIsCaseInsensitive(t *testing.T) {
	for _, id := range []string{
		"/subscriptions/00000000-0000-0000-0000-000000000001/resourcegroups/rg-test/providers/microsoft.operationalinsights/workspaces/log",
		"/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/Microsoft.OperationalInsights/workspaces/log",
	} {
		_, err := azure.NewTestClient("http://x", http.DefaultClient).WithLogs("http://127.0.0.1:1", http.DefaultClient).QueryLogs(context.Background(), id, "T", time.Now(), time.Now())
		if err != nil && strings.Contains(err.Error(), "is not a Log Analytics workspace") {
			t.Errorf("%s was refused", id)
		}
	}
	if _, err := azure.NewTestClient("http://x", http.DefaultClient).WithLogs("http://127.0.0.1:1", http.DefaultClient).QueryLogs(context.Background(), "/subscriptions/s/../../x", "T", time.Now(), time.Now()); err == nil || !strings.Contains(err.Error(), "is not a Log Analytics workspace") {
		t.Errorf("a path outside the workspace was accepted: %v", err)
	}
}

func metricServer(t *testing.T, body string) *Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	return NewService(azure.NewTestClient(srv.URL, srv.Client()))
}

func metricSignal(t *testing.T, agg, grain string) (healthmodels.Entity, healthmodels.Signal) {
	t.Helper()
	e := entityWith(t, `{"azureResource": {"azureResourceId": "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st"}}`)
	return e, healthmodels.Signal{SignalKind: "AzureResourceMetric", SignalQuery: healthmodels.SignalQuery{
		MetricName: "M", AggregationType: agg, TimeGrain: grain, DimensionFilter: "ApiName eq '*'"}}
}

func TestSignalDataMetricScalesToTheWindow(t *testing.T) {
	from := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	one := `{"value": [{"id": "x", "name": {"value": "M"}, "timeseries": [{"data": [{"timeStamp": "2026-11-01T10:00:00Z", "total": 30, "average": 4}]}]}]}`
	svc := metricServer(t, one)
	e, sig := metricSignal(t, "Total", "PT5M")
	series, err := svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 15*time.Minute)
	if err != nil || len(series.Values) != 1 || series.Values[0] != 10 || series.Per != "per 5 min, averaged over 15 min buckets" {
		t.Errorf("total = %+v, %v; want 10 per 5 min", series, err)
	}
	e, sig = metricSignal(t, "Average", "PT5M")
	series, err = svc.SignalData(context.Background(), "m", e, sig, from, from.Add(time.Hour), 15*time.Minute)
	if err != nil || len(series.Values) != 1 || series.Values[0] != 4 || series.Per != "15 min buckets" {
		t.Errorf("average = %+v, %v; want 4 unchanged", series, err)
	}
}
