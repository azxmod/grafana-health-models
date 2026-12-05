package timeline

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
)

// An opening that is older than the end leaves it, and an event written again changes nothing.
func TestAnOlderOpeningAndARepeatedEventLeaveTheEnd(t *testing.T) {
	store := testStore(t)
	ctx := t.Context()
	d, _ := store.H()
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	n, _ := d.IncidentNumber(ctx, "m", "Checkout", t0)
	rec := func(kind alertevents.Kind, key string, at time.Time) {
		if err := store.Record(ctx, alertevents.Event{Model: "m", Entity: "Checkout", Fired: t0, Key: key, At: at, Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	end := t0.Add(10 * time.Minute)
	rec(alertevents.Recovered, "r", end)
	rec(alertevents.Back, "older", t0.Add(5*time.Minute))
	if in, _, _ := d.IncidentByNumber(ctx, n); !in.Ended.Equal(end) {
		t.Errorf("an older opening moved the end to %v", in.Ended)
	}
	rec(alertevents.Back, "later", t0.Add(12*time.Minute))
	if in, _, _ := d.IncidentByNumber(ctx, n); !in.Ended.IsZero() {
		t.Errorf("a later opening left the end at %v", in.Ended)
	}
	rec(alertevents.Recovered, "r", end) // (the same key again: stored once, so it ends nothing)
	if in, _, _ := d.IncidentByNumber(ctx, n); !in.Ended.IsZero() {
		t.Errorf("a repeated event ended the incident again: %v", in.Ended)
	}
}
