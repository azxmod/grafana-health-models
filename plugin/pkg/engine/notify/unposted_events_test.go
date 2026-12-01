package notify

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

// An alert nothing is posted for (notifications off) still has its Fired and Recovered rows, each once.
func TestAnUnpostedAlertHasItsFiredAndRecoveredEvents(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.ops = offOps
	t0 := time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC)
	alert := func(status string) card.Alert {
		a := notifytest.Alert(status, "Degraded")
		a.Labels["fired"] = t0.Format(time.RFC3339)
		a.StartsAt = t0
		if status == "resolved" {
			a.EndsAt = t0.Add(10 * time.Minute)
		}
		return a
	}
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("firing")}})
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("firing")}}) // Grafana repeats it
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("resolved")}})
	notifyOf(t, n, card.Payload{Alerts: []card.Alert{alert("resolved")}})
	if got, want := kinds(mem), []alertevents.Kind{alertevents.Fired, alertevents.Recovered}; !slices.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	fired := of(mem, alertevents.Fired)[0]
	if fired.Detail["state"] != "Degraded" || fired.Image != "" || !fired.At.Equal(t0) {
		t.Errorf("fired %+v", fired)
	}
	if r := of(mem, alertevents.Recovered)[0]; !r.At.Equal(t0.Add(10*time.Minute)) || r.Detail["openSeconds"] != int64(600) {
		t.Errorf("recovered %+v", r)
	}
}

// The Fired event written without a card is replaced by the posted card's, with its image: still one row.
func TestThePostedCardsFiredEventReplacesTheUnpostedOne(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	ctx := context.Background()
	p := notifytest.On("checkout", "firing", "Unhealthy")
	n.numberFiring(p)
	if got := of(mem, alertevents.Fired); len(got) != 1 || got[0].Image != "" {
		t.Fatalf("before the post: %+v", got)
	}
	if err := n.send(ctx, p, card.GraphImage{MomentPNG: "png-bytes"}, nil); err != nil {
		t.Fatal(err)
	}
	got := of(mem, alertevents.Fired)
	if len(got) != 1 || got[0].Image == "" {
		t.Fatalf("after the post: %+v", got)
	}
}

// An alert whose fired time has fractions of a second is numbered under whole seconds (the incident rows' key), and the
// events of the unposted alert, of the posted card and of the recovery all carry that time: one Fired, one Recovered.
func TestAFractionalFiredTimeGivesOneFiredAndOneRecovered(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	t0 := time.Date(2026, 10, 22, 9, 12, 0, 835_000_000, time.UTC)
	p := notifytest.On("checkout", "firing", "Unhealthy")
	p.Alerts[0].Labels["fired"] = t0.Format(time.RFC3339Nano)
	p.Alerts[0].StartsAt = t0
	n.numberFiring(p)
	if err := n.send(context.Background(), p, card.GraphImage{MomentPNG: "png-bytes"}, nil); err != nil {
		t.Fatal(err)
	}
	got := of(mem, alertevents.Fired)
	if len(got) != 1 || got[0].Image == "" || !got[0].Fired.Equal(t0.Truncate(time.Second)) {
		t.Fatalf("fired events %+v", got)
	}
	r := p
	r.Alerts = []card.Alert{p.Alerts[0]}
	r.Alerts[0].Status, r.Alerts[0].EndsAt = "resolved", t0.Add(time.Minute)
	n.endResolved(r)
	for _, e := range mem.Events() {
		if !e.Fired.Equal(t0.Truncate(time.Second)) {
			t.Errorf("%s event under %v", e.Kind, e.Fired)
		}
	}
}
