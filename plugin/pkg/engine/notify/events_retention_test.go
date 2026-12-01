package notify

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
)

// The events go by the timeline retention, not by the records retention: an event older than the records are kept
// stays, one older than the timeline retention goes.
func TestEventsArePrunedByTheTimelineRetention(t *testing.T) {
	ctx := context.Background()
	n, _ := testNotifier(t, &fakeBot{})
	mem := &alertevents.Memory{}
	n.events = mem
	n.eventsKeep = 400 * 24 * time.Hour
	now := time.Now()
	for name, age := range map[string]time.Duration{"recent": 24 * time.Hour, "past-records": 200 * 24 * time.Hour, "past-timeline": 500 * 24 * time.Hour} {
		_ = mem.Record(ctx, alertevents.Event{Model: "m", Entity: "e", Fired: now.Add(-age), At: now.Add(-age), Kind: alertevents.Kind(name)})
	}
	n.pruneEvents(ctx)
	if got := mem.Events(); len(got) != 2 {
		t.Fatalf("%d events left, want the two within the timeline retention: %+v", len(got), got)
	}
}
