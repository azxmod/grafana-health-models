package datasource

import (
	"context"
	"encoding/json"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestAzureAlertURL(t *testing.T) {
	const model = "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/m"
	// The entity's history has the change 4 ms before the alert's key, as in a real model
	changed := time.UnixMilli(1792503563787)
	alert := func(name, source, condition string) healthmodels.Alert {
		return healthmodels.Alert{ID: "/alerts/" + name, SourceCreatedID: source, Condition: condition}
	}
	// Newest first
	alerts := []healthmodels.Alert{
		alert("unhealthy-firing", "m-k_orders_Unhealthy_1792503600000", "Fired"),
		alert("degraded-other", "m-k_orders_Degraded_1792400000000", "Resolved"),
		alert("degraded-exact", "m-k_orders_Degraded_1792503563791", "Resolved"),
		alert("degraded-older", "m-k_orders_Degraded_1792300000000", "Resolved"),
	}
	cases := []struct {
		name, state string
		changedAt   time.Time
		want        string
	}{
		{"the exact state change", "Degraded", changed, "degraded-exact"},
		{"else the newest for that state", "Degraded", time.Time{}, "degraded-other"},
		{"a firing one for the state first", "Unhealthy", time.Time{}, "unhealthy-firing"},
		{"without a state, the newest firing", "", time.Time{}, "unhealthy-firing"},
	}
	for _, c := range cases {
		if got := azureAlertURL(alerts, model, "orders", c.state, c.changedAt); !strings.HasSuffix(got, "%2Falerts%2F"+c.want) {
			t.Errorf("%s: %s", c.name, got)
		}
	}
	if got := azureAlertURL(nil, model, "orders", "Degraded", changed); got != "https://portal.azure.com/#resource"+model+"/alerts" {
		t.Errorf("without alerts, the model's alerts: %s", got)
	}
}

// querySource has an entity with one signal and answers its DataQuery with what Query holds.
type querySource struct {
	dstest.Source
	Query healthmodels.SignalDataQuery
}

func (s querySource) Entity(_ context.Context, _, name string) (*healthmodels.Entity, error) {
	var e healthmodels.Entity
	_ = json.Unmarshal([]byte(`{"name": "web", "properties": {"signalGroups": {"datasources": {"signals": [{"name": "errors", "displayName": "Errors",
		"evaluationRules": {"degradedRule": {"operator": "GreaterThan", "threshold": 5}}}]}}}}`), &e)
	return &e, nil
}

func (s querySource) DataQuery(context.Context, string, healthmodels.Entity, healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	return s.Query, nil
}

func callSignalQuery(t *testing.T, d *Datasource, rawQuery string) (int, string) {
	t.Helper()
	var status int
	var body string
	err := d.CallResource(context.Background(), &backend.CallResourceRequest{Method: "GET", Path: "signal-query", URL: "signal-query?" + rawQuery},
		backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error {
			status, body = r.Status, string(r.Body)
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	return status, body
}

func TestSignalQueryResource(t *testing.T) {
	ref := &healthmodels.DatasourceRef{Type: "prometheus", UID: "prom"}
	d := ds(core.Env{Sources: healthmodels.Sources{querySource{dstest.Source{Prefix: "m/", Model: "shop"},
		healthmodels.SignalDataQuery{Datasource: ref, Query: json.RawMessage(`{"expr":"up"}`)}}}})
	status, body := callSignalQuery(t, d, "modelId=m/shop&entity=web&signal=errors")
	if status != 200 || !strings.Contains(body, `"datasource":{"type":"prometheus","uid":"prom"}`) || !strings.Contains(body, `"query":{"expr":"up"}`) ||
		!strings.Contains(body, `"title":"Errors"`) || !strings.Contains(body, `"#FFBF00"`) {
		t.Errorf("signal-query = %d %s; want the datasource, query, title and thresholds", status, body)
	}
	for _, bad := range []string{"entity=web&signal=errors", "modelId=m/shop&signal=errors", "modelId=m/shop&entity=web", "modelId=m/shop&entity=web&signal=nope"} {
		if status, _ := callSignalQuery(t, d, bad); status != 400 {
			t.Errorf("signal-query?%s = %d; want 400", bad, status)
		}
	}

	d = ds(core.Env{Sources: healthmodels.Sources{querySource{dstest.Source{Prefix: "m/", Model: "shop"}, healthmodels.SignalDataQuery{Note: "not charted: test"}}}})
	if _, body := callSignalQuery(t, d, "modelId=m/shop&entity=web&signal=errors"); !strings.Contains(body, `"note":"not charted: test"`) {
		t.Errorf("a source's note: %s", body)
	}
}
