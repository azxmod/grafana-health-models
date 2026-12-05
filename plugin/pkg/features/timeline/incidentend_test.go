package timeline

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
)

// The incident's end follows its events: a recovery sets it, the alert raised again clears it, and an alert that starts
// within two minutes of it is the incident.
func TestRecordedEventsSetTheIncidentsEnd(t *testing.T) {
	store := testStore(t)
	ctx := t.Context()
	d, _ := store.H()
	t0 := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	n, err := d.IncidentNumber(ctx, "/Subs/M", "Checkout", t0)
	if err != nil {
		t.Fatal(err)
	}
	rec := func(kind alertevents.Kind, key string, at time.Time) {
		if err := store.Record(ctx, alertevents.Event{Model: "/Subs/M", Entity: "Checkout", Fired: t0, Key: key, At: at, Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	ended := func() time.Time {
		in, _, _ := d.IncidentByNumber(ctx, n)
		return in.Ended
	}
	rec(alertevents.Fired, "f", t0)
	if !ended().IsZero() {
		t.Fatalf("open incident ended at %v", ended())
	}
	rec(alertevents.Recovered, "r", t0.Add(10*time.Minute))
	if !ended().Equal(t0.Add(10 * time.Minute)) {
		t.Fatalf("ended at %v", ended())
	}
	if start, ok, _ := d.IncidentStartNear(ctx, "/subs/m", "checkout", t0.Add(11*time.Minute), db2min); !ok || !start.Equal(t0) {
		t.Errorf("an alert 1 minute after the end: %v %v", start, ok)
	}
	rec(alertevents.Back, "b", t0.Add(12*time.Minute))
	if !ended().IsZero() {
		t.Errorf("reopened incident ended at %v", ended())
	}
}

const db2min = 2 * time.Minute
