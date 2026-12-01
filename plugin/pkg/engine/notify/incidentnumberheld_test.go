package notify

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

type holdAll struct{}

func (holdAll) Hold(context.Context, card.Payload, time.Time) *records.Mute {
	return &records.Mute{Muted: card.Muted{Maintenance: true}}
}

// A notification a mute or a maintenance window holds back has a number as well.
func TestIncidentIsNumberedWhenMutedOrHeld(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	muted := notifytest.On("checkout", "firing", "Degraded")
	if err := n.messages.SetMute(card.GroupKey(muted), records.Mute{Muted: card.Muted{By: "editor"}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	notifyOf(t, n, muted)
	if mem.Numbers() != 1 {
		t.Fatalf("muted: %d numbers, want 1", mem.Numbers())
	}
	n.Use(Hooks{Windows: holdAll{}})
	notifyOf(t, n, notifytest.On("search", "firing", "Degraded"))
	if mem.Numbers() != 2 {
		t.Fatalf("held by a maintenance window: %d numbers, want 2", mem.Numbers())
	}
}

// The next severity of an entity, raised as the last one ends and nobody was told of either, is the same incident: the
// notification's earlier alert, or a numbered incident that began just before, gives its start. The model's ID may have
// another case.
func TestUnpostedEscalationIsOneIncident(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.ops = offOps
	t0 := time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC)
	degraded := notifytest.Alert("resolved", "Degraded")
	degraded.Labels["fired"] = t0.Format(time.RFC3339)
	degraded.StartsAt, degraded.EndsAt = t0, t0.Add(5*time.Minute)
	unhealthy := notifytest.Alert("firing", "Unhealthy")
	unhealthy.Labels["fired"] = t0.Add(5 * time.Minute).Format(time.RFC3339)
	unhealthy.StartsAt, unhealthy.EndsAt = t0.Add(5*time.Minute), time.Time{}

	// Both alerts in one notification
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{degraded, unhealthy}})
	if mem.Numbers() != 1 {
		t.Fatalf("both in one notification: %d numbers, want 1", mem.Numbers())
	}
	// The Unhealthy alone, the model's ID in another case, 3 minutes after the Degraded one ended (the notification said
	// when): more than the gap, so it is another incident
	alone := notifytest.Alert("firing", "Unhealthy")
	alone.Labels["model_id"] = strings.ToUpper(notifytest.ShopID)
	alone.Labels["fired"] = t0.Add(8 * time.Minute).Format(time.RFC3339)
	alone.StartsAt = t0.Add(8 * time.Minute)
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alone}})
	if mem.Numbers() != 2 {
		t.Errorf("an alert 3 minutes after the incident ended is another incident: %d numbers, want 2", mem.Numbers())
	}
	// The next severity a minute after the incident's start joins the numbered incident
	soon := notifytest.Alert("firing", "Unhealthy")
	soon.Labels["model_id"] = strings.ToUpper(notifytest.ShopID)
	soon.Labels["fired"] = t0.Add(time.Minute).Format(time.RFC3339)
	soon.StartsAt = t0.Add(time.Minute)
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{soon}})
	if mem.Numbers() != 2 {
		t.Errorf("an alert within the gap of a numbered incident's start: %d numbers, want 2", mem.Numbers())
	}
}
