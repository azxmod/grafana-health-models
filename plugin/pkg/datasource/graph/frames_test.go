package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core/incidents"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Based on the "Entities - Get" sample in the Health Models REST API reference.
const sampleEntity = `{
  "name": "orders-db",
  "properties": {
    "displayName": "Orders Database",
    "icon": {"iconName": "SQLDatabase"},
    "healthObjective": 99.5,
    "impact": "Standard",
    "healthState": "Healthy",
    "tags": {"team": "data"},
    "alerts": {"unhealthy": {"severity": "Sev0", "description": "Orders can't be stored."}},
    "signalGroups": {
      "azureResource": {
        "azureResourceId": "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.Sql/servers/s/databases/orders",
        "signals": [
          {"signalKind": "AzureResourceMetric", "name": "sql-cpu", "displayName": "CPU utilization", "dataUnit": "Percent",
           "status": {"healthState": "Healthy", "value": 38.5, "reportedAt": "2026-05-04T09:30:00.000Z"},
           "evaluationRules": {"degradedRule": {"operator": "GreaterThan", "threshold": 70},
                               "unhealthyRule": {"operator": "Dynamic", "sensitivity": "High"}}}
        ],
        "resourceHealth": {"enabled": "Enabled", "signalName": "resourcehealth-availabilitystate",
          "status": {"healthState": "Healthy", "reportedAt": "2026-05-04T09:30:00.000Z", "availabilityState": "Available", "summary": "The database is available."}}
      },
      "azureLogAnalytics": {"logAnalyticsWorkspaceResourceId": "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/logs-rg/providers/Microsoft.OperationalInsights/workspaces/logs", "signals": []},
      "azureMonitorWorkspace": {"azureMonitorWorkspaceResourceId": "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/prom-rg/providers/Microsoft.Monitor/accounts/prom", "signals": []},
      "external": {"signals": [{"signalKind": "External", "name": "probe", "status": {"healthState": "Degraded", "error": "probe timeout"}}]},
      "dependencies": {"aggregationType": "MinHealthy"}
    }
  }
}`

func TestFramesFromSampleEntity(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(sampleEntity), &e); err != nil {
		t.Fatal(err)
	}

	sig := signalsFrame(&e, "", nil)
	if sig.Rows() != 3 {
		t.Fatalf("signals rows = %d, want 3 (metric, external, resource health)", sig.Rows())
	}
	if got := dstest.Col(sig, "Thresholds (D/U)").At(0).(string); got != "> 70 % / dynamic (High)" {
		t.Errorf("thresholds = %q", got)
	}
	if got := dstest.Col(sig, "Result").At(0).(string); got != "38.5 %" {
		t.Errorf("result = %q", got)
	}
	if got := dstest.Col(sig, "Type").At(0).(string); got != "Azure resource metric" {
		t.Errorf("type = %q", got)
	}
	if got := dstest.Col(sig, "Details").At(1).(string); got != "probe timeout" {
		t.Errorf("external signal details = %q", got)
	}
	// A signal's error is its Error column and its info, not its Result
	if got := dstest.Col(sig, "Result").At(1).(string); got != "–" {
		t.Errorf("external signal result = %q, want a dash", got)
	}
	if got := dstest.Col(sig, "Error").At(1).(string); got != "probe timeout" {
		t.Errorf("external signal error = %q", got)
	}
	if got := dstest.Col(sig, "Error").At(0).(string); got != "" {
		t.Errorf("error of a signal without one = %q", got)
	}
	// The sample's metric signal leaves its metric to a signal definition; external and Resource Health have none
	for row := 0; row < 3; row++ {
		if info := dstest.Col(sig, "Info").At(row).(*string); info != nil {
			t.Errorf("row %d info = %q, want none", row, *info)
		}
	}
	for row, want := range []string{
		"**Reported:** 2026-05-04 09:30:00 UTC", "**Error:** probe timeout",
		"**Reported:** 2026-05-04 09:30:00 UTC\n\n**Context:** The database is available\\.",
	} {
		if info := dstest.Col(sig, "Result info").At(row).(*string); info == nil || *info != want {
			t.Errorf("row %d result info = %v, want %q", row, info, want)
		}
	}
	if got := dstest.Col(sig, "Name").At(2).(string); got != "Resource health" {
		t.Errorf("last row = %q, want the resource health signal", got)
	}

	ent := entityFrame(&e, nil, "SQL database")
	var details []string
	for i := 0; i < ent.Rows(); i++ {
		details = append(details, fmt.Sprintf("%s=%s %s", dstest.Col(ent, "Property").At(i), dstest.Col(ent, "Value").At(i), dstest.Col(ent, "link").At(i)))
	}
	if got, want := strings.Join(details, "\n"), strings.Join([]string{
		"Display name=Orders Database ", "Health state=Healthy ",
		"Dependencies configuration=Min healthy ", "Health objective=99.5 % ", "Resource type=SQL database ",
		"Azure resource=rg/orders https://portal.azure.com/#resource/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.Sql/servers/s/databases/orders",
		"Log Analytics workspace=logs-rg/logs https://portal.azure.com/#resource/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/logs-rg/providers/Microsoft.OperationalInsights/workspaces/logs",
		"Azure Monitor workspace=prom-rg/prom https://portal.azure.com/#resource/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/prom-rg/providers/Microsoft.Monitor/accounts/prom",
		"Tags=team : data ",
	}, "\n"); got != want {
		t.Errorf("entity details:\n%s\nwant:\n%s", got, want)
	}

	rel := healthmodels.Relationship{Name: "root-orders"}
	rel.Properties.ParentEntityName, rel.Properties.ChildEntityName = "root", "orders-db"
	alerts := []healthmodels.Alert{
		{EntityName: "orders-db", Condition: "Fired"}, {EntityName: "orders-db", Condition: "Resolved"}, {EntityName: "other", Condition: "Fired"},
	}
	g := graphFrames("m", []healthmodels.Entity{e}, []healthmodels.Relationship{rel}, alerts, map[string]float64{"orders-db": 99.75}, nil)
	if g[0].Rows() != 1 || dstest.Col(g[0], "icon").At(0).(string) != "SQLDatabase" || g[1].Rows() != 1 {
		t.Errorf("graph frames = %v", g)
	}
	if fired, active := dstest.Col(g[0], "alerts").At(0).(int64), dstest.Col(g[0], "activeAlerts").At(0).(int64); fired != 2 || active != 1 {
		t.Errorf("alert counts = %d fired, %d active, want 2, 1", fired, active)
	}
	if got := dstest.Col(g[0], "tags").At(0).(string); got != `{"team":"data"}` {
		t.Errorf("tags = %s", got)
	}
	if !dstest.Col(g[0], "commitment").At(0).(bool) {
		t.Error("commitment = false, want true")
	}
	if obj, ach := dstest.Col(g[0], "objective").At(0).(*float64), dstest.Col(g[0], "achieved").At(0).(*float64); obj == nil || *obj != 99.5 || ach == nil || *ach != 99.75 {
		t.Errorf("objective, achieved = %v, %v, want 99.5, 99.75", obj, ach)
	}
}

func TestFormatValue(t *testing.T) {
	for _, c := range []struct {
		v    float64
		unit string
		want string
	}{
		{4, "Percent", "4 %"}, {0.1666, "Percent", "~0.17 %"}, {12000, "Count", "12,000"},
		{13509.734, "", "~13509.73"}, {3.19 * 1024 * 1024, "Bytes", "3.19 MiB"}, {-1500000, "Count", "-1,500,000"},
	} {
		if got := healthmodels.FormatValue(c.v, c.unit); got != c.want {
			t.Errorf("FormatValue(%v, %q) = %q, want %q", c.v, c.unit, got, c.want)
		}
	}
}

func TestGraphFramesTypeIcon(t *testing.T) {
	e := healthmodels.Entity{Name: "store"}
	f := graphFrames("m", []healthmodels.Entity{e}, nil, nil, nil, map[string]nodeExtras{"store": {resourceType: "Storage account", typeIcon: "database"}})
	typ, _ := f[0].FieldByName("resourceType")
	icon, _ := f[0].FieldByName("typeIcon")
	if typ == nil || icon == nil || typ.At(0).(string) != "Storage account" || icon.At(0).(string) != "database" {
		t.Errorf("resourceType, typeIcon = %v, %v", typ, icon)
	}
}

// A card's bell counts incidents: the alerts of one entity that follow each other are one, firing or not.
func TestGraphCountsIncidentsNotAlerts(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"name": "web", "properties": {"displayName": "Web"}}`), &e); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	end := t0.Add(10 * time.Minute)
	alerts := []healthmodels.Alert{
		{EntityName: "web", Condition: "Resolved", Fired: t0, Resolved: &end},
		{EntityName: "web", Condition: "Fired", Fired: t0.Add(10 * time.Minute)},
	}
	rows := incidents.Rows(context.Background(), nil, appdata.Endpoint{}, "m", alerts, t0, t0.Add(time.Hour))
	g := graphFrames("m", []healthmodels.Entity{e}, nil, rows, nil, nil)
	if fired, active := dstest.Col(g[0], "alerts").At(0).(int64), dstest.Col(g[0], "activeAlerts").At(0).(int64); fired != 1 || active != 1 {
		t.Errorf("counts = %d, %d, want 1 incident, 1 active", fired, active)
	}
}

// A card carries the first error among the entity's signals, else its Resource Health's, else nothing, and only
// while the entity is Unknown.
func TestGraphFramesSignalError(t *testing.T) {
	entity := func(name, properties string) healthmodels.Entity {
		e := healthmodels.Entity{Name: name}
		if err := json.Unmarshal([]byte(properties), &e.Properties); err != nil {
			t.Fatal(err)
		}
		return e
	}
	entities := []healthmodels.Entity{
		entity("first", `{"signalGroups":{"azureResource":{"signals":[{"name":"ok"},{"name":"a","status":{"error":"metrics query failed"}},{"name":"b","status":{"error":"second"}}]}}}`),
		entity("rh", `{"signalGroups":{"azureResource":{"signals":[{"name":"ok"}],"resourceHealth":{"status":{"error":"not supported"}}}}}`),
		entity("none", `{"signalGroups":{"azureResource":{"signals":[{"name":"ok"}]}}}`),
		entity("healthy", `{"healthState":"Healthy","signalGroups":{"azureResource":{"signals":[{"name":"a","status":{"error":"x"}}]}}}`),
	}
	f := graphFrames("m", entities, nil, nil, nil, nil)
	col, _ := f[0].FieldByName("signalError")
	for i, want := range []string{"metrics query failed", "not supported", "", ""} {
		if got := col.At(i).(string); got != want {
			t.Errorf("entity %d signalError = %q, want %q", i, got, want)
		}
	}
}
