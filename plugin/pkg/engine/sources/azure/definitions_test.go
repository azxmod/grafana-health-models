package azurehm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestWithDefinitions(t *testing.T) {
	const model = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"
	var gets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets = append(gets, r.URL.Path)
		if !strings.HasSuffix(r.URL.Path, "/signaldefinitions/latency") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"properties": {"signalKind": "AzureResourceMetric", "metricNamespace": "Microsoft.Web/sites",
			"metricName": "HttpResponseTime", "aggregationType": "Average", "timeGrain": "PT5M", "refreshInterval": "PT5M"}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))

	var e healthmodels.Entity
	_ = json.Unmarshal([]byte(`{"properties": {"signalGroups": {"azureResource": {"signals": [
		{"name": "a", "signalKind": "AzureResourceMetric", "signalDefinitionName": "latency"},
		{"name": "b", "signalKind": "AzureResourceMetric", "signalDefinitionName": "latency", "timeGrain": "PT15M"},
		{"name": "c", "signalKind": "AzureResourceMetric", "metricName": "Requests"}]}}}}`), &e)
	if err := svc.WithDefinitions(context.Background(), model, &e); err != nil {
		t.Fatal(err)
	}
	s := e.Properties.SignalGroups.AzureResource.Signals
	if s[0].MetricName != "HttpResponseTime" || s[0].TimeGrain != "PT5M" || s[0].RefreshInterval != "PT5M" || s[1].TimeGrain != "PT15M" ||
		s[1].AggregationType != "Average" || s[2].MetricName != "Requests" || len(gets) != 1 {
		t.Errorf("signals %+v after %v; want the definition's fields where the signal has none, read once", s, gets)
	}
}

func TestWithDefinitionsCachesAndSkipsFailures(t *testing.T) {
	const model = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"
	var mu sync.Mutex
	var gets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gets = append(gets, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/signaldefinitions/errors"):
			_, _ = w.Write([]byte(`{"properties": {"signalKind": "LogAnalyticsQuery", "queryText": "AppRequests", "refreshInterval": "PT5M"}}`))
		case strings.HasSuffix(r.URL.Path, "/signaldefinitions/latency"):
			_, _ = w.Write([]byte(`{"properties": {"signalKind": "LogAnalyticsQuery", "queryText": "AppRequests | summarize avg(DurationMs)", "refreshInterval": "PT1H"}}`))
		default:
			http.Error(w, `{"error": {"code": "NotFound"}}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	now := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }

	entity := func() healthmodels.Entity {
		var e healthmodels.Entity
		_ = json.Unmarshal([]byte(`{"properties": {"signalGroups": {"azureLogAnalytics": {"signals": [
			{"name": "a", "signalKind": "LogAnalyticsQuery", "signalDefinitionName": "errors", "queryText": "own"},
			{"name": "b", "signalKind": "LogAnalyticsQuery", "signalDefinitionName": "gone"},
			{"name": "c", "signalKind": "LogAnalyticsQuery", "signalDefinitionName": "latency", "queryText": "own", "refreshInterval": "PT5M"}]}}}}`), &e)
		return e
	}
	e := entity()
	err := svc.WithDefinitions(context.Background(), model, &e)
	if err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("error = %v, want the missing definition named", err)
	}
	s := e.Properties.SignalGroups.AzureLogAnalytics.Signals
	// a has its own query but no refresh interval: the definition's interval, its own query kept
	if s[0].QueryText != "own" || s[0].RefreshInterval != "PT5M" {
		t.Errorf("a = %+v, want its own query and the definition's refresh interval", s[0].SignalQuery)
	}
	// b's definition can't be read: b stays as it is, the others are filled in anyway
	if s[1].QueryText != "" {
		t.Errorf("b = %+v, want unchanged", s[1].SignalQuery)
	}
	// c has everything: its definition isn't read
	if s[2].RefreshInterval != "PT5M" {
		t.Errorf("c = %+v, want unchanged", s[2].SignalQuery)
	}
	sort.Strings(gets)
	if strings.Join(gets, ",") != "errors,gone" {
		t.Errorf("reads = %v, want errors and gone", gets)
	}

	// Within 10 minutes the read definition comes from the cache; the failed one is read again
	gets = nil
	now = now.Add(9 * time.Minute)
	e = entity()
	_ = svc.WithDefinitions(context.Background(), model, &e)
	if strings.Join(gets, ",") != "gone" || e.Properties.SignalGroups.AzureLogAnalytics.Signals[0].RefreshInterval != "PT5M" {
		t.Errorf("reads after 9 min = %v, want only the failed one again", gets)
	}
	gets = nil
	now = now.Add(2 * time.Minute)
	e = entity()
	_ = svc.WithDefinitions(context.Background(), model, &e)
	sort.Strings(gets)
	if strings.Join(gets, ",") != "errors,gone" {
		t.Errorf("reads after 11 min = %v, want both again", gets)
	}
}
