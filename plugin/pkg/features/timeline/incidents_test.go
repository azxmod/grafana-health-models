package timeline

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// An alert that went Degraded, Unhealthy, Degraded and recovered is one incident: the card's open time, the worst
// severity, the end of the recovery.
func TestIncidentOfAnEscalatedAndRecoveredAlert(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	ev := func(min int, kind, detail string) db.AlertEvent {
		return db.AlertEvent{Model: "m", Entity: "Checkout", Fired: t0, At: t0.Add(time.Duration(min) * time.Minute), Kind: kind, Detail: detail}
	}
	got := incidentsOf([]db.AlertEvent{
		ev(0, "fired", `{"state":"Degraded","severity":"Sev2"}`),
		ev(5, "state", `{"from":"Degraded","to":"Unhealthy","fromSeverity":"Sev2","toSeverity":"Sev3"}`),
		ev(10, "state", `{"from":"Unhealthy","to":"Degraded","fromSeverity":"Sev3","toSeverity":"Sev2"}`),
		ev(15, "recovered", `{}`),
		{Model: "m", Entity: "Search", Fired: t0.Add(time.Hour), At: t0.Add(time.Hour), Kind: "fired", Detail: `{"state":"Degraded","severity":"Sev2"}`},
	})
	if len(got) != 2 || got[0].Entity != "Search" || got[0].Ended != 0 {
		t.Fatalf("got %+v", got)
	}
	in := got[1]
	if in.State != "Unhealthy" || in.Severity != "Sev3" || in.Fired != t0.UnixMilli() || in.Ended != t0.Add(15*time.Minute).UnixMilli() {
		t.Errorf("incident: %+v", in)
	}
}

// An incident says how it ended by the last ending event, and nothing while it is open or after it came back.
func TestIncidentEnding(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	of := func(entity string, events ...[2]string) Incident {
		var evs []db.AlertEvent
		for i, e := range events {
			evs = append(evs, db.AlertEvent{Model: "m", Entity: entity, Fired: t0, At: t0.Add(time.Duration(i) * time.Minute), Kind: e[0], Detail: e[1]})
		}
		return incidentsOf(evs)[0]
	}
	fired := [2]string{"fired", `{"state":"Degraded"}`}
	for name, c := range map[string]struct {
		in   Incident
		want string
	}{
		"recovered": {of("a", fired, [2]string{"recovered", `{}`}), "recovered"},
		"resolved":  {of("b", fired, [2]string{"resolved", `{"reason":"done"}`}), "resolved"},
		"paused":    {of("c", fired, [2]string{"closed", `{"why":"paused"}`}), "paused"},
		"no why":    {of("d", fired, [2]string{"closed", `{}`}), "closed"},
		"open":      {of("e", fired), ""},
		"came back": {of("f", fired, [2]string{"closed", `{"why":"paused"}`}, [2]string{"back", `{"state":"Degraded"}`}), ""},
	} {
		if c.in.Ending != c.want {
			t.Errorf("%s: ending %q, want %q", name, c.in.Ending, c.want)
		}
	}
}
