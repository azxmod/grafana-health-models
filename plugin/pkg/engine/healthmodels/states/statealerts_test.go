package states

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestStateAlertsRaiseOneAlertPerUnhealthyOrDegradedEntity(t *testing.T) {
	var entities []healthmodels.Entity
	if err := json.Unmarshal([]byte(`[
		{"name": "shop", "properties": {"healthState": "Healthy"}},
		{"name": "search", "properties": {"healthState": "Unknown"}},
		{"name": "quiet", "properties": {"healthState": "Unhealthy"}},
		{"name": "onlyunhealthy", "properties": {"healthState": "Degraded", "alerts": {"unhealthy": {"severity": "Sev1"}}}},
		{"name": "web", "properties": {"healthState": "Degraded", "alerts": {"degraded": {"severity": "Sev3"}}, "signalGroups": {"azureResource": {"signals": [
			{"name": "latency", "status": {"healthState": "Degraded", "value": 910}}]}}}},
		{"name": "checkout", "properties": {"displayName": "Checkout", "healthState": "Unhealthy", "alerts": {"unhealthy": {"severity": "Sev0"}}, "signalGroups": {"azureResource": {"signals": [
			{"name": "errors", "displayName": "Error rate", "status": {"healthState": "Unhealthy", "value": 7}},
			{"name": "queue", "status": {"healthState": "Healthy"}}]}}}}]`), &entities); err != nil {
		t.Fatal(err)
	}
	m := healthmodels.Model{ID: "/m/shop", Name: "shop"}
	web := time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)
	checkout := web.Add(time.Hour)
	alerts, err := StateAlerts(healthmodels.AlertFromGrafana, m.ID, m, entities, func(e healthmodels.Entity) (time.Time, error) {
		if e.Name == "web" {
			return web, nil
		}
		return checkout, nil
	}, SignalIssues)
	if err != nil || len(alerts) != 2 {
		t.Fatalf("%d alerts, %v; want 2", len(alerts), err)
	}
	a := alerts[0] // newest first
	if a.EntityName != "checkout" || a.Entity != "Checkout" || a.Severity != "Sev0" || a.Condition != "Fired" || a.Name != "Checkout is unhealthy" ||
		a.Description != "Error rate" || a.ModelID != m.ID || !a.NoSourceLinks || a.Source != healthmodels.AlertFromGrafana || !a.Fired.Equal(checkout) {
		t.Errorf("checkout alert = %+v", a)
	}
	if want := "/m/shop/alerts/checkout/Unhealthy/" + strconv.FormatInt(checkout.UnixMilli(), 10); a.ID != want {
		t.Errorf("ID = %s; want %s", a.ID, want)
	}
	if !strings.HasPrefix(a.SourceCreatedID, "shop-grafana_checkout_Unhealthy_") {
		t.Errorf("SourceCreatedID = %s", a.SourceCreatedID)
	}
	if w := alerts[1]; w.Severity != "Sev3" || w.Description != "latency" || w.Entity != "web" {
		t.Errorf("web alert = %+v; want Sev2, the failing signal's name without its reading", w)
	}
}
