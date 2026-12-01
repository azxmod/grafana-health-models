package azurehm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

type fakeProm []healthmodels.QueryDatasource

func (f fakeProm) PrometheusDatasources(context.Context) ([]healthmodels.QueryDatasource, error) {
	return f, nil
}

type failingProm struct{}

func (failingProm) PrometheusDatasources(context.Context) ([]healthmodels.QueryDatasource, error) {
	return nil, errors.New("Get http://grafana.internal:3000/api/plugins: refused")
}

// Several datasources on the workspace: the first by name wins. A failure gives a fixed sentence, never its text.
func TestPromDatasourceChoiceAndFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"properties":{"metrics":{"prometheusQueryEndpoint":"https://shop.prometheus.monitor.azure.com"}}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	svc.SetPrometheus(fakeProm{{UID: "b", Name: "Zeta", URL: "https://shop.prometheus.monitor.azure.com"},
		{UID: "a", Name: "alpha", URL: "https://shop.prometheus.monitor.azure.com"}}, nil)
	if uid, _ := svc.promDatasource(context.Background(), promWorkspace); uid != "a" {
		t.Errorf("uid %q; want the first by name (alpha)", uid)
	}

	svc.SetPrometheus(failingProm{}, nil)
	_, note := svc.promDatasource(context.Background(), promWorkspace)
	if note == "" || strings.Contains(note, "grafana.internal") || strings.Contains(note, "refused") {
		t.Errorf("note %q; want a fixed sentence without the error's text", note)
	}

	forbidden := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"AuthorizationFailed","message":"object 'x' over scope '/subscriptions/s/resourceGroups/r'"}}`))
	}))
	defer forbidden.Close()
	svc = NewService(azure.NewTestClient(forbidden.URL, forbidden.Client()))
	svc.SetPrometheus(fakeProm{{UID: "a", URL: "https://x.example"}}, nil)
	_, note = svc.promDatasource(context.Background(), promWorkspace)
	if !strings.Contains(note, "query endpoint can't be read") || strings.Contains(note, "subscriptions") || strings.Contains(note, "AuthorizationFailed") {
		t.Errorf("note %q; want a fixed sentence without the ARM text", note)
	}
}

const promWorkspace = "/subscriptions/s/resourceGroups/r/providers/Microsoft.Monitor/accounts/shop"

func promEntity(t *testing.T) healthmodels.Entity {
	return entityWith(t, `{"azureMonitorWorkspace": {"azureMonitorWorkspaceResourceId": "`+promWorkspace+`"}}`)
}

var promSignal = healthmodels.Signal{SignalKind: "PrometheusMetricsQuery", SignalQuery: healthmodels.SignalQuery{QueryText: "up"}}

func TestSameAddress(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"https://x.prometheus.monitor.azure.com", "https://X.prometheus.monitor.azure.com/", true},
		{"https://x.prometheus.monitor.azure.com:443/", "x.prometheus.monitor.azure.com", true},
		{"https://x.prometheus.monitor.azure.com", "https://y.prometheus.monitor.azure.com", false},
		{"", "", false},
	} {
		if got := sameAddress(c.a, c.b); got != c.want {
			t.Errorf("sameAddress(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

// The datasource is found by the workspace's query endpoint (read once), a fixed one wins, and none gives the notice.
func TestPromDataQuery(t *testing.T) {
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		if !strings.HasPrefix(r.URL.Path, promWorkspace) || r.URL.Query().Get("api-version") == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"properties":{"metrics":{"prometheusQueryEndpoint":"https://shop.northeurope.prometheus.monitor.azure.com"}}}`))
	}))
	defer srv.Close()
	svc := NewService(azure.NewTestClient(srv.URL, srv.Client()))
	e := promEntity(t)
	ctx := context.Background()

	svc.SetPrometheus(fakeProm{{UID: "other", URL: "https://elsewhere.example"}, {UID: "amw", URL: "https://shop.northeurope.prometheus.monitor.azure.com/"}}, nil)
	for range 2 {
		q, err := svc.DataQuery(ctx, "m", e, promSignal)
		if err != nil || q.Datasource == nil || q.Datasource.UID != "amw" || q.Datasource.Type != "prometheus" || !q.Recorded ||
			!strings.Contains(string(q.Query), `"expr":"up"`) || !strings.Contains(string(q.Query), `"range":true`) {
			t.Fatalf("matched: %+v, %v", q, err)
		}
	}
	if reads.Load() != 1 {
		t.Errorf("the workspace was read %d times; want once", reads.Load())
	}

	svc.SetPrometheus(fakeProm{{UID: "amw", URL: "https://shop.northeurope.prometheus.monitor.azure.com"}}, map[string]string{strings.ToUpper(promWorkspace): "fixed"})
	if q, _ := svc.DataQuery(ctx, "m", e, promSignal); q.Datasource == nil || q.Datasource.UID != "fixed" {
		t.Errorf("fixed: %+v; want the datasource of the setting", q)
	}

	svc.SetPrometheus(fakeProm{{UID: "other", URL: "https://elsewhere.example"}}, nil)
	q, err := svc.DataQuery(ctx, "m", e, promSignal)
	if err != nil || q.Datasource != nil || !q.Reads || !strings.Contains(q.Info, "no Prometheus datasource") {
		t.Errorf("none: %+v, %v; want the recorded values and the notice", q, err)
	}
}
