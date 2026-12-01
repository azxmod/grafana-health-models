package healthmodels

import "testing"

func TestIsCommitment(t *testing.T) {
	objective := 99.5
	var plain, promised, root Entity
	promised.Name, promised.Properties.HealthObjective = "checkout", &objective
	root.Name, root.Properties.HealthObjective = "shop", &objective
	plain.Name, plain.Properties.Tags = "db", map[string]string{"commitment": "true"} // a tag makes no commitment
	for _, c := range []struct {
		e    Entity
		want bool
	}{{promised, true}, {plain, false}, {root, false}} {
		if got := IsCommitment(c.e, "shop"); got != c.want {
			t.Errorf("IsCommitment(%s) = %v, want %v", c.e.Name, got, c.want)
		}
	}
	if got := ModelName("/subscriptions/s/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"); got != "shop" {
		t.Errorf("ModelName = %q", got)
	}
	if got := ModelName("custom/shop"); got != "shop" {
		t.Errorf("ModelName = %q", got)
	}
}

func TestHasAlertsOfAnEntity(t *testing.T) {
	var e Entity
	if HasAlerts(e) {
		t.Error("no alert configuration: want false")
	}
	e.Properties.Alerts = &EntityAlerts{Unhealthy: &AlertConfig{Severity: "Sev1"}}
	if !HasAlerts(e) {
		t.Error("unhealthy alert configured: want true")
	}
	if c := AlertFor(e, "Unhealthy"); c == nil || c.Severity != "Sev1" {
		t.Errorf("AlertFor Unhealthy = %v, want Sev1", c)
	}
	if AlertFor(e, "Degraded") != nil || AlertFor(e, "Healthy") != nil {
		t.Error("a state without an alert: want nil")
	}
}
