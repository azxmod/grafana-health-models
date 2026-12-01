package timeline

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// An incident says what the card said made it fire, of the worst state it reached.
func TestIncidentCauseIsTheWorstStates(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	ev := func(min int, kind, detail string) db.AlertEvent {
		return db.AlertEvent{Model: "m", Entity: "Checkout", Fired: t0, At: t0.Add(time.Duration(min) * time.Minute), Kind: kind, Detail: detail}
	}
	got := incidentsOf([]db.AlertEvent{
		ev(0, "fired", `{"state":"Degraded","severity":"Sev2","cause":"Checkout errors is Degraded"}`),
		ev(5, "state", `{"to":"Unhealthy","toSeverity":"Sev3"}`),
		ev(10, "recovered", `{}`),
	})
	if len(got) != 1 || got[0].Cause != "Checkout errors is Degraded" {
		t.Errorf("incident = %+v, want the cause the card said when it fired", got)
	}
	// A worse opening event brings its own cause
	got = incidentsOf([]db.AlertEvent{
		ev(0, "fired", `{"state":"Degraded","cause":"a"}`),
		ev(1, "back", `{"state":"Unhealthy","cause":"b"}`),
	})
	if got[0].Cause != "b" {
		t.Errorf("cause = %q, want the worst state's, b", got[0].Cause)
	}
}
