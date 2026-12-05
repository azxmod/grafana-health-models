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

// resolvedFor is the resolved notification of an alert Grafana stopped for the reason (grafana_state_reason).
func resolvedFor(reason string) card.Payload {
	a := alert("resolved", "Unhealthy")
	a.Annotations = map[string]string{card.StateReasonAnnotation: reason}
	return card.Payload{Status: "resolved", Alerts: []card.Alert{a}}
}

func closedEvent(mem *alertevents.Memory) (alertevents.Event, bool) {
	for _, e := range mem.Events() {
		if e.Kind == alertevents.Closed {
			return e, true
		}
	}
	return alertevents.Event{}, false
}

// A paused or deleted rule resolves its alerts while the commitment may still fail: the card closes in its own words,
// with one thread line and one Closed event, and no Recovered.
func TestAnAlertStoppedByGrafanaClosesTheCardWithItsReason(t *testing.T) {
	for _, tc := range []struct{ reason, heading, phrase string }{
		{"Paused", "Checkout: alert rule paused", "alert rule paused"},
		{"RuleDeleted", "Checkout: alert rule removed", "alert rule removed"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			f := &fakeBot{}
			n, mem := eventsNotifier(t, f)
			firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
			sendAll(t, n, firing)
			f.Calls = nil
			if code, _ := notifyCall(t, n, resolvedFor(tc.reason)); code != 204 {
				t.Fatalf("answered %d", code)
			}
			s := notifytest.LastUpdate(t, f)
			if !strings.Contains(s, tc.heading) || strings.Contains(s, "recovered") {
				t.Errorf("the closed card:\n%s", s)
			}
			if len(f.Replies) != 1 || !strings.Contains(strings.ToLower(threadOf(f)), tc.phrase) {
				t.Errorf("thread: %s", threadOf(f))
			}
			c, _ := n.messages.Get(degradedKey(firing))
			if !c.Resolved || c.Closed == nil || c.Closed.Why == "" {
				t.Errorf("record: resolved %v, closed %+v", c.Resolved, c.Closed)
			}
			e, ok := closedEvent(mem)
			if !ok || e.Detail["reason"] != tc.phrase {
				t.Errorf("events %v, closed %+v", kinds(mem), e.Detail)
			}
			for _, k := range kinds(mem) {
				if k == alertevents.Recovered {
					t.Error("a Recovered event")
				}
			}
		})
	}
}

// A resolve without a reason is a recovery, and an alert of the group that still fires keeps the card open.
func TestAnOrdinaryResolveStaysARecovery(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	sendAll(t, n, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}})
	if _, ok := card.WhyOfPayload(resolvedFor("MissingSeries")); ok {
		t.Error("MissingSeries is not a closing reason")
	}
	notifyCall(t, n, card.Payload{Status: "resolved", Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	if _, ok := closedEvent(mem); ok {
		t.Error("an ordinary resolve closed the card")
	}
}

// The model's Notifications off closes its open cards as "notifications turned off", also in the timeline.
func TestNotificationsOffClosesWithItsOwnEvent(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	sendAll(t, n, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}})
	n.ops = offOps
	notifyCall(t, n, card.Payload{Status: "resolved", Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	e, ok := closedEvent(mem)
	if !ok || e.Detail["reason"] != "notifications turned off" {
		t.Errorf("events %v, %+v", kinds(mem), e.Detail)
	}
}

// The watcher closes a card whose alert Grafana no longer has, once that has lasted the grace; an alert that is
// back clears the wait.
func TestTheWatcherClosesACardWhoseAlertIsGone(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	graphOf(t, n, "Unhealthy") // the entity still fails: no recovery
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	am := alertmanagerOf(n)
	ctx := t.Context()
	n.messages.Open() // (the card is open)

	check := func() { c, _ := n.messages.Get(key); n.checkGone(ctx, key, c) }
	check()
	if c, _ := n.messages.Get(key); c.Resolved || (c.Timeline != nil && !c.Timeline.Missing.IsZero()) {
		t.Fatal("the alert is there: nothing starts")
	}
	am.Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}) // no resolve reached us, the alert is gone
	check()
	c, _ := n.messages.Get(key)
	if c.Resolved || c.Timeline == nil || c.Timeline.Missing.IsZero() {
		t.Fatalf("first look: the wait should start, resolved %v", c.Resolved)
	}
	am.Seen(firing) // back: the wait is cleared
	check()
	if c, _ := n.messages.Get(key); !c.Timeline.Missing.IsZero() {
		t.Fatal("the alert came back: the wait should clear")
	}
	am.Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	check()
	c, _ = n.messages.Get(key)
	tl := c.Timeline.Clone()
	tl.Missing, tl.Misses = time.Now().Add(-endings.Grace(n.checkEvery())-time.Second), 1
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	check()
	c, _ = n.messages.Get(key)
	if !c.Resolved || c.Closed == nil || c.Closed.Why != card.WhyGone {
		t.Fatalf("record %+v", c.Closed)
	}
	if e, ok := closedEvent(mem); !ok || e.Detail["reason"] != "alert no longer active" {
		t.Errorf("events %v", kinds(mem))
	}
	if !strings.Contains(notifytest.LastUpdate(t, f), "Checkout: alert no longer active") || !strings.Contains(threadOf(f), "Alert no longer active") {
		t.Errorf("card or thread: %s", threadOf(f))
	}
}

// Without a reading of the Alertmanager nothing is closed; test and demo cards close by age.
func TestTestCardsCloseByAge(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	a := alert("firing", "Unhealthy")
	a.Labels = map[string]string{"model_id": notifytest.ShopID, "entity": "checkout", "commitment": "Checkout", "test": "true", "state": "Unhealthy"}
	a.StartsAt = time.Now()
	p := card.Payload{Alerts: []card.Alert{a}}
	sendAll(t, n, p)
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(p))
	c, _ := n.messages.Get(key)
	if n.checkGone(t.Context(), key, c) {
		t.Fatal("a new test card closed")
	}
	tl := c.Timeline.Clone()
	tl.Since = time.Now().Add(-testCardAge - time.Minute)
	c.Timeline = tl
	if !n.checkGone(t.Context(), key, c) {
		t.Fatal("an old test card stayed open")
	}
	if got, _ := n.messages.Get(key); got.Closed == nil || got.Closed.Why != card.WhyAged {
		t.Errorf("record %+v", got.Closed)
	}
}
