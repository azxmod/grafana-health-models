package notify

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// An incident nothing was posted for ends when its resolved notification arrives: an alert within two minutes of that end
// is the same incident, one more than two minutes after it is another.
func TestAnUnpostedIncidentEndsWithItsResolvedNotification(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.ops = offOps
	t0 := time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC)
	alert := func(status string, after time.Duration) card.Alert {
		a := notifytest.Alert(status, "Degraded")
		a.Labels["fired"] = t0.Add(after).Format(time.RFC3339)
		a.StartsAt = t0.Add(after)
		return a
	}
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("firing", 0)}})
	resolved := alert("resolved", 0)
	resolved.EndsAt = t0.Add(10 * time.Minute)
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{resolved}})
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("firing", 11*time.Minute)}})
	if mem.Numbers() != 1 {
		t.Errorf("an alert 1 minute after the end: %d numbers, want 1", mem.Numbers())
	}
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("firing", 14*time.Minute)}})
	if mem.Numbers() != 2 {
		t.Errorf("an alert 4 minutes after the end: %d numbers, want 2", mem.Numbers())
	}
}
