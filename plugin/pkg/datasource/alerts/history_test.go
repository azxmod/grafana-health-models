package alerts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// An app that doesn't answer leaves the alerts merged by their gap; one that answers gives the incidents of its events.
func TestHistoryRowsFallBackToTheGapWhenTheAppFails(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	t1, t2 := t0.Add(5*time.Minute), t0.Add(6*time.Minute)
	alerts := []healthmodels.Alert{
		{Entity: "Checkout", Severity: "Sev2", SourceCreatedID: "m-k_Checkout_Degraded_1", Condition: "Resolved", Fired: t0, Resolved: &t1},
		{Entity: "Checkout", Severity: "Sev3", SourceCreatedID: "m-k_Checkout_Unhealthy_1", Condition: "Resolved", Fired: t1, Resolved: &t2},
	}
	fail := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`[{"entity":"Checkout","fired":` + strconv.FormatInt(t0.UnixMilli(), 10) + `,"ended":` + strconv.FormatInt(t2.UnixMilli(), 10) + `,"severity":"Sev3"}]`))
	}))
	defer srv.Close()
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL, backend.AppClientSecret: "token"}))
	d := ds(core.Env{AppHTTP: srv.Client()})

	rows := d.historyRows(ctx, "m", alerts, t0, t2)
	if len(rows) != 1 || rows[0].Severity != "Sev3" {
		t.Errorf("fallback: %+v", rows)
	}
	fail = false
	rows = d.historyRows(ctx, "m", alerts, t0, t2)
	if len(rows) != 1 || rows[0].Severity != "Sev3" || !rows[0].Resolved.Equal(t2) {
		t.Errorf("from the events: %+v", rows)
	}
}

// Raised counts incidents, as the History view lists them; Active counts the alerts firing.
func TestAlertCountRaisedCountsIncidents(t *testing.T) {
	now := time.Now()
	src := listed{Source: dstest.Source{Prefix: "/", Model: "shop"}, alerts: []healthmodels.Alert{
		{EntityName: "web", Severity: "Sev2", Condition: "Fired", Fired: now.Add(-30 * time.Minute)},
		{EntityName: "web", Severity: "Sev3", Condition: "Fired", Fired: now.Add(-29 * time.Minute)},
	}}
	d := ds(core.Env{Sources: healthmodels.Sources{src}, App: allAlerts()})
	f := query(t, d, `{"queryType":"alertCount","modelId":"/shop"}`).Frames[0]
	if dstest.Col(f, "Active").At(0) != int64(2) || dstest.Col(f, "Raised").At(0) != int64(1) {
		t.Errorf("Active %v, Raised %v; want 2 and 1", dstest.Col(f, "Active").At(0), dstest.Col(f, "Raised").At(0))
	}
}
