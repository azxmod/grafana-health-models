package incidents

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestIncidentsAreOneRowWithTheWorstSeverity(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	at := func(m int) *time.Time { x := t0.Add(time.Duration(m) * time.Minute); return &x }
	mk := func(sev string, from int, to *time.Time) healthmodels.Alert {
		a := healthmodels.Alert{Entity: "Checkout", EntityName: "checkout", Severity: sev, SourceCreatedID: created(sev), Condition: "Fired",
			Fired: t0.Add(time.Duration(from) * time.Minute), Resolved: to, Description: "was " + sev}
		if to != nil {
			a.Condition = "Resolved"
		}
		return a
	}
	got := Merge([]healthmodels.Alert{
		mk("Sev2", 30, at(35)), // a later incident
		mk("Sev2", 0, at(10)),  // Degraded, then Unhealthy, then Degraded again, then healthy
		mk("Sev3", 10, at(15)),
		mk("Sev2", 15, at(18)),
	})
	if len(got) != 2 {
		t.Fatalf("%d rows, want 2: %+v", len(got), got)
	}
	if got[0].Fired != *at(30) {
		t.Errorf("the newest is first: %v", got[0].Fired)
	}
	in := got[1]
	if in.Severity != "Sev3" || in.Description != "was Sev3" || in.Fired != t0 || in.Resolved == nil || !in.Resolved.Equal(*at(18)) || in.Condition != "Resolved" {
		t.Errorf("incident: %+v", in)
	}
}

func TestIncidentStaysOpenWhileAnAlertIs(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	end := t0.Add(10 * time.Minute)
	got := Merge([]healthmodels.Alert{
		{Entity: "Checkout", Severity: "Sev2", SourceCreatedID: created("Sev2"), Condition: "Resolved", Fired: t0, Resolved: &end},
		{Entity: "Checkout", Severity: "Sev3", SourceCreatedID: created("Sev3"), Condition: "Fired", Fired: t0.Add(5 * time.Minute)},
	})
	if len(got) != 1 || got[0].Resolved != nil || got[0].Condition != "Fired" || got[0].Severity != "Sev3" {
		t.Errorf("got %+v", got)
	}
}
