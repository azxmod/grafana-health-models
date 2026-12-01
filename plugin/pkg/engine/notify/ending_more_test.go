package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/endings"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// waitedOut makes the card's alert missed longer than the grace, as the watcher would have found over rounds.
func waitedOut(t *testing.T, n *Notifier, key string) records.Card {
	t.Helper()
	c, _ := n.messages.Get(key)
	tl := c.Timeline.Clone()
	tl.Missing, tl.Misses = time.Now().Add(-endings.Grace(n.checkEvery())-time.Second), 1
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	return c
}

// A lost resolve of an entity that is Healthy now closes the card as the recovery it was: a Recovered event, a card
// that says recovered and a thread line, no "no longer active".
func TestALostResolveOfAHealthyEntityClosesAsARecovery(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	recoveredEntity(t, n)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	c := waitedOut(t, n, key)
	if !n.checkGone(t.Context(), key, c) {
		t.Fatal("the card stayed open")
	}
	got, _ := n.messages.Get(key)
	if !got.Resolved || got.Closed != nil {
		t.Errorf("record resolved %v, closed %+v: want a plain recovery", got.Resolved, got.Closed)
	}
	var recovered, closed bool
	for _, k := range kinds(mem) {
		recovered = recovered || k == alertevents.Recovered
		closed = closed || k == alertevents.Closed
	}
	if !recovered || closed {
		t.Errorf("events %v: want Recovered and no Closed", kinds(mem))
	}
	if s := notifytest.LastUpdate(t, f); !strings.Contains(s, "recovered") || strings.Contains(s, "no longer active") {
		t.Errorf("the card:\n%s", s)
	}
	if len(f.Replies) == 0 {
		t.Error("no thread line for the recovery")
	}
}

// A silenced alert is still active: its card never closes as gone.
func TestASilencedAlertIsNotGone(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	alertmanagerOf(n).Silence(firing)
	for range 3 {
		c, _ := n.messages.Get(key)
		if n.checkGone(t.Context(), key, c) {
			t.Fatal("the card of a silenced alert was closed")
		}
	}
	if c, _ := n.messages.Get(key); c.Resolved || !c.Timeline.Missing.IsZero() {
		t.Errorf("resolved %v, missing %v", c.Resolved, c.Timeline.Missing)
	}
}

// A rule that comes back after a pause continues the same incident and card.
func TestARuleThatComesBackContinuesTheIncident(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	before, _ := n.messages.Get(key)
	if code, _ := notifyCall(t, n, resolvedFor("Paused")); code != 204 {
		t.Fatalf("answered %d", code)
	}
	posts := f.Posts
	sendAll(t, n, firing)
	after, _ := n.messages.Get(key)
	if f.Posts != posts || after.Resolved || after.Closed != nil || !after.Ref.Same(before.Ref) {
		t.Errorf("a new card was posted (%d to %d posts), resolved %v, closed %+v", posts, f.Posts, after.Resolved, after.Closed)
	}
	if !after.Timeline.Since.Equal(before.Timeline.Since) || after.Timeline.Number != before.Timeline.Number {
		t.Errorf("incident %v #%d, was %v #%d", after.Timeline.Since, after.Timeline.Number, before.Timeline.Since, before.Timeline.Number)
	}
}

// After a manual Resolve the next alert is a new incident on a new card.
func TestAfterAManualResolveTheNextAlertIsANewCard(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	c, _ := n.messages.Get(key)
	c.Resolved, c.Closed = true, &card.Closed{By: "bea", At: time.Now()}
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	posts := f.Posts
	sendAll(t, n, firing)
	if f.Posts != posts+1 {
		t.Errorf("posts %d to %d: want a new card", posts, f.Posts)
	}
}

// The Alerts page's rows say what became of the card of an alert closed for a reason, until a card opens again.
func TestEndedAlertsAreListedUntilTheCardOpensAgain(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	if got := n.messages.EndedAlerts(); len(got) != 0 {
		t.Fatalf("an open card is listed as ended: %v", got)
	}
	notifyCall(t, n, resolvedFor("Paused"))
	got := n.messages.EndedAlerts()
	if len(got) != 1 || got[0].Why != card.WhyPaused || got[0].Entity != "checkout" {
		t.Fatalf("ended = %+v", got)
	}
	sendAll(t, n, firing)
	if got := n.messages.EndedAlerts(); len(got) != 0 {
		t.Errorf("a continued card is listed as ended: %v", got)
	}
}
