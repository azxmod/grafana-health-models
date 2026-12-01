package notify

import (
	"testing"
	"time"
)

// A flap is the same incident: the alert that fires again within the cooldown of its card recovering takes the card's
// incident, so it burns no number (the webhook numbers it before the flap is decided).
func TestAFlapBurnsNoNumber(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.cooldown = 10 * time.Minute
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	sendAll(t, n, flapAlert("resolved", "Unhealthy", time.Now().Add(-2*time.Minute)))
	if mem.Numbers() != 1 {
		t.Fatalf("the first incident: %d numbers", mem.Numbers())
	}

	again := flapAlert("firing", "Unhealthy", time.Time{})
	again.Alerts[0].Labels["fired"] = time.Now().UTC().Format(time.RFC3339) // (the alert's own start, later than the card's)
	notifyOf(t, n, again)
	if mem.Numbers() != 1 {
		t.Errorf("a flap numbered another incident: %d numbers, want 1", mem.Numbers())
	}
}
