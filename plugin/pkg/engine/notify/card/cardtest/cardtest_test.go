package cardtest

import (
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

var now = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

const modelID = "/subscriptions/s/resourceGroups/g/providers/Microsoft.CloudHealth/healthmodels/example-shop"

func spec(kind string) Spec {
	return Spec{Kind: kind, Entity: "checkout", GrafanaURL: "http://g:3000", ModelID: modelID, Tenant: "@t/", Now: now}
}

func TestFiringAzureCard(t *testing.T) {
	p := Build(spec("firing"))
	a := p.Alerts[0]
	l := a.Labels
	if p.Status != "firing" || a.Status != "firing" || p.ExternalURL != "http://g:3000/" || !a.EndsAt.IsZero() || !a.StartsAt.Equal(now) {
		t.Errorf("payload: %+v", p)
	}
	for k, want := range map[string]string{
		"alertname": "Health model alert", "test": "true", "model": "example-shop", "model_id": modelID, "entity": "checkout",
		"commitment": "Checkout", "state": "Unhealthy", "severity": "Sev1", "source": "azure", "azure_state": "New",
		"fired":           "2026-10-01T12:00:00Z",
		"azure_model_url": "https://portal.azure.com/#@t/resource" + modelID,
		"azure_alert_url": "https://portal.azure.com/#@t/resource" + modelID + "/alerts",
	} {
		if l[k] != want {
			t.Errorf("label %s = %q, want %q", k, l[k], want)
		}
	}
	if !strings.HasPrefix(card.GroupKey(p), "test|") {
		t.Errorf("group %q is not a test card's", card.GroupKey(p))
	}
}

func TestDegradedUsesTheConfiguredSeverity(t *testing.T) {
	l := Build(spec("degraded")).Alerts[0].Labels
	if l["state"] != "Degraded" || l["severity"] != "Sev2" || l["description"] != "Checkout is slow or failing for some customers." {
		t.Errorf("%v", l)
	}
	if l := Build(Spec{Kind: "degraded", Entity: "search", ModelID: modelID}).Alerts[0].Labels; l["severity"] != "Sev2" || l["description"] != "Customers can't search for products." {
		t.Errorf("an entity without its own degraded alert: %v", l)
	}
}

func TestResolvedAcknowledgedLongGrafanaAlert(t *testing.T) {
	s := spec("resolved")
	s.Ack, s.Long, s.GrafanaAlert, s.Ago, s.ResolvedAgo, s.State = true, true, true, 40, 15, "Unhealthy"
	p := Build(s)
	a := p.Alerts[0]
	if p.Status != "resolved" || !a.StartsAt.Equal(now.Add(-40*time.Minute)) || !a.EndsAt.Equal(now.Add(-15*time.Minute)) {
		t.Errorf("times: %+v", a)
	}
	if a.Labels["source"] != "grafana" || a.Labels["azure_alert_url"] != "" || a.Labels["azure_state"] != "" {
		t.Errorf("a Grafana alert has no Azure alert: %v", a.Labels)
	}
	if !strings.Contains(a.Labels["commitment"], "partner portal") || len(a.Labels["description"]) < 300 {
		t.Errorf("long: %v", a.Labels)
	}
	s.GrafanaAlert = false
	if got := Build(s).Alerts[0].Labels["azure_state"]; got != "Acknowledged" {
		t.Errorf("azure_state %q", got)
	}
}

func TestErrorCardAndDemoRun(t *testing.T) {
	s := spec("error")
	p := Build(s)
	a := p.Alerts[0]
	if a.Labels["alertname"] != "DatasourceError" || a.Annotations["Error"] == "" || len(a.Labels) != 2 {
		t.Errorf("%+v", a)
	}
	s.Kind, s.Demo = "error-resolved", "20261001"
	p = Build(s)
	if p.Status != "resolved" || p.Alerts[0].Labels["demo"] != "20261001" || p.Alerts[0].Labels["test"] != "" {
		t.Errorf("%+v", p)
	}
	if got := card.GroupKey(p); got != "demo|20261001|DatasourceError" {
		t.Errorf("group %q", got)
	}
}

func TestOverridesForAnotherModel(t *testing.T) {
	s := Spec{Kind: "firing", Entity: "web", ModelID: "custom/x", Model: "x", Commitment: "TEST · web", Severity: "Sev2",
		Description: "End-to-end test", NoAzureLinks: true, GrafanaAlert: true, Now: now}
	l := Build(s).Alerts[0].Labels
	if l["model"] != "x" || l["commitment"] != "TEST · web" || l["description"] != "End-to-end test" || l["azure_model_url"] != "" {
		t.Errorf("%v", l)
	}
}
