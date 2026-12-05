package notify

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// An alert more than two minutes after an incident's start, but within two minutes of its end, is the same incident; one
// three minutes after the end is another.
func TestAlertWithinTheGapOfAnIncidentsEndJoinsIt(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.ops = offOps
	t0 := time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC)
	first := notifytest.Alert("firing", "Degraded")
	first.Labels["fired"] = t0.Format(time.RFC3339)
	first.StartsAt = t0
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{first}})
	if mem.Numbers() != 1 {
		t.Fatalf("%d numbers, want 1", mem.Numbers())
	}
	alertevents.Send(mem, alertevents.Event{Model: notifytest.ShopID, Entity: "checkout", Fired: t0, At: t0.Add(10 * time.Minute), Kind: alertevents.Recovered})
	alone := func(after time.Duration) {
		a := notifytest.Alert("firing", "Unhealthy")
		a.Labels["fired"] = t0.Add(after).Format(time.RFC3339)
		a.StartsAt = t0.Add(after)
		notifyOf(t, n, card.Payload{Alerts: []card.Alert{a}})
	}
	alone(11 * time.Minute)
	if mem.Numbers() != 1 {
		t.Errorf("an alert 1 minute after the end: %d numbers, want 1", mem.Numbers())
	}
	alone(13 * time.Minute)
	if mem.Numbers() != 2 {
		t.Errorf("an alert 3 minutes after the end: %d numbers, want 2", mem.Numbers())
	}
}
