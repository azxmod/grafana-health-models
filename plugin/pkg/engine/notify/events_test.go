package notify

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// eventsNotifier is a notifier that records the alert events in memory.
func eventsNotifier(t *testing.T, f *fakeBot) (*Notifier, *alertevents.Memory) {
	n, _ := testNotifier(t, f)
	mem := &alertevents.Memory{}
	n.events = mem
	n.pics.Blobs = mem
	return n, mem
}

func kinds(mem *alertevents.Memory) []alertevents.Kind {
	var out []alertevents.Kind
	for _, e := range mem.Events() {
		out = append(out, e.Kind)
	}
	return out
}

func of(mem *alertevents.Memory, k alertevents.Kind) []alertevents.Event {
	var out []alertevents.Event
	for _, e := range mem.Events() {
		if e.Kind == k {
			out = append(out, e)
		}
	}
	return out
}

// An alert's life is told in order, each event once, all under the incident's fired time: fired, posted, the state
// change, recovered. A notification that repeats adds nothing.
func TestAlertEventsTellTheLifeOfAnAlert(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	sendAll(t, n, notifytest.On("checkout", "firing", "Degraded"))
	sendAll(t, n, notifytest.On("checkout", "firing", "Degraded")) // Grafana repeats it
	sendAll(t, n, notifytest.On("checkout", "firing", "Unhealthy"))
	sendAll(t, n, notifytest.On("checkout", "resolved", "Unhealthy"))
	want := []alertevents.Kind{alertevents.Fired, alertevents.Posted, alertevents.State, alertevents.Recovered}
	if got := kinds(mem); !slices.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	evs := mem.Events()
	if evs[0].Actor != alertevents.Azure || evs[0].Detail["state"] != "Degraded" || evs[0].Commitment != "Checkout" || evs[0].ModelName != "shop" {
		t.Errorf("fired %+v", evs[0])
	}
	if evs[1].Detail["channel"] != "teams" || evs[1].Detail["route"] != "assigned" {
		t.Errorf("posted %+v", evs[1])
	}
	if evs[2].Detail["from"] != "Degraded" || evs[2].Detail["to"] != "Unhealthy" {
		t.Errorf("state %+v", evs[2])
	}
	for _, e := range evs {
		if !e.Fired.Equal(evs[0].Fired) || e.Model != notifytest.ShopID {
			t.Errorf("%s event of another alert: %+v", e.Kind, e)
		}
	}
}

// Events written twice (a restart redoes a step) stay one.
func TestAlertEventsAreOnceAcrossARestart(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	sendAll(t, n, notifytest.On("checkout", "firing", "Unhealthy"))
	for _, e := range mem.Events() {
		if err := mem.Record(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	if got := kinds(mem); !slices.Equal(got, []alertevents.Kind{alertevents.Fired, alertevents.Posted}) {
		t.Fatalf("events %v", got)
	}
}

// What a mute holds back and what is posted when it ends are events, and so is a hand-resolve with who and why.
func TestAlertEventsHeldReleasedAndResolved(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	p := notifytest.On("checkout", "firing", "Unhealthy")
	group := card.GroupKey(p)
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{By: "ann", Reason: "deploy"}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	sendAll(t, n, p)
	held := of(mem, alertevents.Held)
	if len(held) != 1 || held[0].Detail["by"] != "mute" || held[0].Detail["reason"] != "deploy" {
		t.Fatalf("held %+v", held)
	}
	if _, ok, err := n.messages.EndMute(group, nil); err != nil || !ok {
		t.Fatal(ok, err)
	}
	n.ReleaseHeld(context.Background())
	if len(of(mem, alertevents.Released)) != 1 || len(of(mem, alertevents.Posted)) != 1 {
		t.Fatalf("events %v", kinds(mem))
	}

	key := records.CardKeyOf(card.KindTeams, group)
	c, _ := n.messages.Get(key)
	if _, err := n.CloseWithReason(context.Background(), card.Claims{Key: key, Ref: c.Ref}, "bea", "deploy rolled back"); err != nil {
		t.Fatal(err)
	}
	r := of(mem, alertevents.Resolved)
	if len(r) != 1 || r[0].Actor != "bea" || r[0].Detail["reason"] != "deploy rolled back" || r[0].Team != "" {
		t.Fatalf("resolved %+v", r)
	}
}

// A channel that refuses a card is an event once, and the next card it takes is told as delivered after the failure.
func TestAlertEventsDeliveryFailedAndRetried(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	target := "19:nowhere@thread.tacv2"
	n.ops = func() Operations {
		return Operations{Notifications: true, Teams: []Team{{ID: "7", Targets: map[string]string{card.KindTeams: target}}}}
	}
	p := notifytest.On("checkout", "firing", "Unhealthy")
	am := alertmanagerOf(n)
	am.Seen(p)
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err == nil {
		t.Fatal("the channel took the card")
	}
	_ = n.send(context.Background(), p, card.GraphImage{}, nil) // Grafana sends it again: the same failure is one event
	if got := of(mem, alertevents.DeliveryFailed); len(got) != 1 || got[0].Team != "7" {
		t.Fatalf("failed %+v", got)
	}
	target = "19:chan@thread.tacv2"
	n.ops = func() Operations {
		return Operations{Notifications: true, Teams: []Team{{ID: "7", Targets: map[string]string{card.KindTeams: target}}}}
	}
	if err := n.send(context.Background(), p, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if len(of(mem, alertevents.DeliveredAfterRetry)) != 1 {
		t.Fatalf("events %v", kinds(mem))
	}
}

// The image the card was drawn with is the event's, and an image nothing refers to is forgotten with the old events.
func TestAlertEventImagesFollowTheCardAndAreForgotten(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	ctx := context.Background()
	p := notifytest.On("checkout", "firing", "Unhealthy")
	if err := n.send(ctx, p, card.GraphImage{MomentPNG: "png-bytes"}, nil); err != nil {
		t.Fatal(err)
	}
	fired := of(mem, alertevents.Fired)
	if len(fired) != 1 || fired[0].Image == "" {
		t.Fatalf("fired %+v", fired)
	}
	if png, ok, _ := mem.Image(ctx, fired[0].Image); !ok || string(png) != "png-bytes" {
		t.Fatalf("the image is %q %v", png, ok)
	}
	c, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.GroupKey(p)))
	if !n.messages.ImageIDs()[fired[0].Image] || c.Images.Moment != fired[0].Image {
		t.Error("the card's record doesn't refer to the image the event shows")
	}
	// Old events go with their images, except those a card's record names
	if err := mem.Prune(ctx, time.Now().Add(time.Hour), n.messages.ImageIDs()); err != nil {
		t.Fatal(err)
	}
	if len(mem.Events()) != 0 {
		t.Error("old events kept")
	}
	if _, ok, _ := mem.Image(ctx, fired[0].Image); !ok {
		t.Error("the open card's image was forgotten")
	}
	if err := mem.Prune(ctx, time.Now().Add(time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := mem.Image(ctx, fired[0].Image); ok {
		t.Error("an image nothing refers to was kept")
	}
}
