package notify

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// flapAlert is the checkout alert at the status, ending now when it resolved.
func flapAlert(status, state string, ended time.Time) card.Payload {
	a := alert(status, state)
	a.StartsAt = time.Now()
	if status == "resolved" {
		a.EndsAt = ended
	} else {
		a.EndsAt = time.Time{}
	}
	return card.Payload{Status: status, Alerts: []card.Alert{a}}
}

func flapKey() string {
	return records.CardKeyOf(card.KindTeams, card.GroupKey(flapAlert("firing", "Unhealthy", time.Time{})))
}

// repliesWith is how many of the thread's replies say the text.
func repliesWith(f *fakeBot, text string) int {
	n := 0
	for _, r := range f.Replies {
		if b, _ := json.Marshal(r); strings.Contains(string(b), text) {
			n++
		}
	}
	return n
}

func countKind(mem *alertevents.Memory, k alertevents.Kind) int {
	n := 0
	for _, e := range mem.Events() {
		if e.Kind == k {
			n++
		}
	}
	return n
}

// An alert that fires again within the cooldown of its card recovering is the same incident and card: the thread says the
// first time only, the card counts every time, the timeline has a row for each, and nothing mentions again.
func TestAnAlertFiringAgainWithinTheCooldownContinuesItsCard(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.cooldown = 10 * time.Minute
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	before, _ := n.messages.Get(flapKey())

	sendAll(t, n, flapAlert("resolved", "Unhealthy", time.Now().Add(-2*time.Minute)), flapAlert("firing", "Unhealthy", time.Time{}))
	if f.Posts != 1 {
		t.Fatalf("%d cards; want the one, continued (calls %v)", f.Posts, f.Calls)
	}
	c, _ := n.messages.Get(flapKey())
	if c.Resolved || c.Timeline.Flapped != 1 || c.Timeline.Number != before.Timeline.Number || !c.Timeline.Since.Equal(before.Timeline.Since) {
		t.Errorf("record: resolved %v, flapped %d, number %d (was %d), since %v (was %v)", c.Resolved, c.Timeline.Flapped,
			c.Timeline.Number, before.Timeline.Number, c.Timeline.Since, before.Timeline.Since)
	}
	if got := repliesWith(f, "Flapping: fired again 2 min after recovering"); got != 1 {
		t.Errorf("%d thread replies with the flapping line; want 1: %s", got, repliesText(t, f))
	}
	if last := string(mustJSON(t, f.Updates[len(f.Updates)-1])); !strings.Contains(last, "Flapping · 1×") {
		t.Errorf("the card has no flapping badge: %s", last)
	}

	// A second time: the card counts it, the thread says nothing more (the recovery in between neither)
	replies := len(f.Replies)
	sendAll(t, n, flapAlert("resolved", "Unhealthy", time.Now().Add(-time.Minute)), flapAlert("firing", "Unhealthy", time.Time{}))
	c, _ = n.messages.Get(flapKey())
	if f.Posts != 1 || c.Timeline.Flapped != 2 {
		t.Errorf("posts %d, flapped %d; want 1 and 2", f.Posts, c.Timeline.Flapped)
	}
	if len(f.Replies) != replies {
		t.Errorf("the thread said more: %s", repliesText(t, f))
	}
	if last := string(mustJSON(t, f.Updates[len(f.Updates)-1])); !strings.Contains(last, "Flapping · 2×") {
		t.Errorf("the card's badge is not 2×: %s", last)
	}
	if got := countKind(mem, alertevents.Flapping); got != 2 {
		t.Errorf("%d flapping events (%v); want 2", got, kinds(mem))
	}
	if got := countKind(mem, alertevents.Fired); got != 1 {
		t.Errorf("%d fired events; the incident is one", got)
	}
}

// Past the cooldown the alert is a new incident on a new card; with the entity healthy for the whole cooldown the thread
// says how it flapped, once.
func TestTheEndOfFlappingIsToldOnceAndALaterAlertIsANewIncident(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	n.cooldown = 10 * time.Minute
	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}),
		flapAlert("resolved", "Unhealthy", time.Now().Add(-2*time.Minute)), flapAlert("firing", "Unhealthy", time.Time{}),
		flapAlert("resolved", "Unhealthy", time.Now()))

	n.flapEnds(t.Context())
	if strings.Contains(repliesText(t, f), "Recovered after flapping") {
		t.Fatal("the end was told before the cooldown passed")
	}
	c, _ := n.messages.Get(flapKey())
	c.At = c.At.Add(-11 * time.Minute)
	c.Payload.Alerts[0].EndsAt = time.Now().Add(-11 * time.Minute)
	if err := n.messages.Put(flapKey(), c); err != nil {
		t.Fatal(err)
	}
	n.flapEnds(t.Context())
	n.flapEnds(t.Context())
	if got := repliesWith(f, "Recovered after flapping once in"); got != 1 {
		t.Errorf("%d thread replies with the end; want 1: %s", got, repliesText(t, f))
	}
	ended := 0
	for _, e := range mem.Events() {
		if e.Kind == alertevents.Updated && strings.Contains(e.Detail["text"].(string), "Recovered after flapping") {
			ended++
		}
	}
	if ended != 1 {
		t.Errorf("%d end rows; want 1", ended)
	}

	sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
	if f.Posts != 2 {
		t.Errorf("%d cards; want a new one after the cooldown", f.Posts)
	}
}

// A card whose recovery is older than the cooldown, one closed by a person and a notifier with the rule off post a new
// card.
func TestNoFlapOutsideTheRule(t *testing.T) {
	for name, set := range map[string]func(n *Notifier){
		"too late": func(n *Notifier) {
			c, _ := n.messages.Get(flapKey())
			c.At = c.At.Add(-time.Hour)
			c.Payload.Alerts[0].EndsAt = time.Now().Add(-time.Hour)
			_ = n.messages.Put(flapKey(), c)
		},
		"closed by a person": func(n *Notifier) {
			c, _ := n.messages.Get(flapKey())
			c.Closed = &card.Closed{By: "admin", At: time.Now()}
			_ = n.messages.Put(flapKey(), c)
		},
		"rule off": func(n *Notifier) { n.cooldown = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeBot{}
			n, _ := testNotifier(t, f)
			n.cooldown = 10 * time.Minute
			sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}), flapAlert("resolved", "Unhealthy", time.Now()))
			set(n)
			sendAll(t, n, flapAlert("firing", "Unhealthy", time.Time{}))
			if f.Posts != 2 {
				t.Errorf("%d cards; want a new one", f.Posts)
			}
		})
	}
}
