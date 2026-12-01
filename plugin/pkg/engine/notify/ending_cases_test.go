package notify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/endings"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// withHistory is the graph querier with an entityHistory answer of its own: the states, or unreadable.
type withHistory struct {
	base       graph.Querier
	states     []string
	unreadable bool
}

func (h *withHistory) QueryFramesBetween(ctx context.Context, q map[string]any, from, to string) ([]frames.Frame, error) {
	if q["queryType"] != "entityHistory" {
		return h.base.QueryFramesBetween(ctx, q, from, to)
	}
	if h.unreadable {
		return nil, errors.New("history unavailable")
	}
	col := make([]any, len(h.states))
	for i, s := range h.states {
		col[i] = s
	}
	return []frames.Frame{{Name: "checkout", Cols: map[string][]any{"State": col}}}, nil
}

func historyOf(n *Notifier, states ...string) *withHistory {
	h := &withHistory{base: n.pics.Graphs, states: states}
	n.pics.Graphs = h
	return h
}

// missedFor makes the card's alert missed in one look already, long enough ago: the next look closes it.
func missedFor(t *testing.T, n *Notifier, key string, ago time.Duration) {
	t.Helper()
	c, _ := n.messages.Get(key)
	tl := c.Timeline.Clone()
	tl.Missing, tl.Misses = time.Now().Add(-ago), 1
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
}

func look(t *testing.T, n *Notifier, key string) bool {
	t.Helper()
	c, _ := n.messages.Get(key)
	return n.checkGone(t.Context(), key, c)
}

// An alert that comes back says so in a thread line and a Back event of its own, never "from resolved"; a second pause
// and resume gets its own event (the events' keys don't collide).
func TestAnAlertThatComesBackSaysSoInItsThreadAndTimeline(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	for round := 1; round <= 2; round++ {
		if code, _ := notifyCall(t, n, resolvedFor("Paused")); code != 204 {
			t.Fatalf("answered %d", code)
		}
		sendAll(t, n, firing)
		back := 0
		for _, e := range mem.Events() {
			if e.Kind == alertevents.Back {
				back++
				if e.Detail["state"] != "Unhealthy" || e.Detail["after"] != "alert rule paused" {
					t.Errorf("back event %v", e.Detail)
				}
			}
			if e.Kind == alertevents.State {
				t.Errorf("a state event %v: the card didn't change state", e.Detail)
			}
		}
		if back != round {
			t.Errorf("round %d: %d back events", round, back)
		}
	}
	thread := threadOf(f)
	line := `"text":"Checkout  Alert back · Unhealthy (Sev1) (after: alert rule paused)"`
	if strings.Contains(thread, "resolved") || strings.Count(thread, line) < 1 { // (the second one may wait: replies in quick succession are kept together)
		t.Errorf("resolved %v, lines %d", strings.Contains(thread, "resolved"), strings.Count(thread, line))
	}
}

// A card closed for a reason continues only while nothing recovered: the entity's history has no Healthy stretch since.
func TestACardContinuesOnlyWhileNothingRecovered(t *testing.T) {
	for _, tc := range []struct {
		name       string
		states     []string
		unreadable bool
		ago        time.Duration
		continues  bool
	}{
		{"never healthy", []string{"Unhealthy", "Degraded"}, false, 72 * time.Hour, true},
		{"recovered meanwhile", []string{"Unhealthy", "Healthy", "Unhealthy"}, false, time.Minute, false},
		{"history unreadable, soon", nil, true, time.Hour, true},
		{"history unreadable, long ago", nil, true, 25 * time.Hour, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeBot{}
			n, _ := eventsNotifier(t, f)
			graphOf(t, n, "Unhealthy")
			h := historyOf(n, tc.states...)
			h.unreadable = tc.unreadable
			firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
			sendAll(t, n, firing)
			key := degradedKey(firing)
			before, _ := n.messages.Get(key)
			notifyCall(t, n, resolvedFor("Paused"))
			c, _ := n.messages.Get(key)
			c.Closed.At = time.Now().Add(-tc.ago)
			if err := n.messages.Put(key, c); err != nil {
				t.Fatal(err)
			}
			posts := f.Posts
			sendAll(t, n, firing)
			after, _ := n.messages.Get(key)
			continued := f.Posts == posts && after.Ref.Same(before.Ref)
			if continued != tc.continues {
				t.Fatalf("continued %v, want %v (posts %d to %d)", continued, tc.continues, posts, f.Posts)
			}
			if !tc.continues && (after.Resolved || after.Closed != nil) {
				t.Errorf("the new card is not open: %+v", after.Closed)
			}
		})
	}
}

// Slow rules: the grace is two check intervals, and one look is never enough.
func TestAGoneAlertWaitsTwoChecksOnSlowRules(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	graphOf(t, n, "Unhealthy")
	n.SetCheck(10 * time.Minute)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	missedFor(t, n, key, 6*time.Minute) // over five minutes, under two checks
	if look(t, n, key) {
		t.Fatal("closed before two checks")
	}
	missedFor(t, n, key, 21*time.Minute)
	if !look(t, n, key) {
		t.Fatal("not closed after two checks")
	}
	// A single look over the grace (after a restart that began the wait) is not enough
	n2, _ := eventsNotifier(t, &fakeBot{})
	graphOf(t, n2, "Unhealthy")
	sendAll(t, n2, firing)
	alertmanagerOf(n2).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	c, _ := n2.messages.Get(key)
	tl := c.Timeline.Clone()
	tl.Missing = time.Now().Add(-time.Hour)
	c.Timeline = tl
	_ = n2.messages.Put(key, c)
	if look(t, n2, key) {
		t.Error("closed at the first look")
	}
	if c, _ := n2.messages.Get(key); c.Timeline.Misses != 1 {
		t.Errorf("misses = %d", c.Timeline.Misses)
	}
}

// When Grafana's Alertmanager can't be read nothing changes: no wait starts, no card closes.
func TestNothingChangesWhenTheAlertmanagerCantBeRead(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	graphOf(t, n, "Healthy")
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	missedFor(t, n, key, time.Hour)
	n.activeNow = func(context.Context, map[string]string) ([]card.Alert, error) {
		return nil, errors.New("403 Forbidden")
	}
	events := len(mem.Events())
	if look(t, n, key) {
		t.Fatal("closed without reading the Alertmanager")
	}
	c, _ := n.messages.Get(key)
	if c.Resolved || c.Timeline.Misses != 1 || len(mem.Events()) != events {
		t.Errorf("resolved %v, misses %d, events %d to %d", c.Resolved, c.Timeline.Misses, events, len(mem.Events()))
	}
}

// A gone alert whose entity isn't exactly Healthy (failing, Unknown or not in the graph) is gone, not recovered.
func TestAGoneAlertRecoversOnlyForAHealthyEntity(t *testing.T) {
	for _, state := range []string{"Degraded", "Unknown", ""} {
		t.Run("entity "+state, func(t *testing.T) {
			f := &fakeBot{}
			n, _ := eventsNotifier(t, f)
			graphOf(t, n, state)
			firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
			sendAll(t, n, firing)
			key := degradedKey(firing)
			alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
			missedFor(t, n, key, time.Hour)
			if !look(t, n, key) {
				t.Fatal("the card stayed open")
			}
			if c, _ := n.messages.Get(key); c.Closed == nil || c.Closed.Why != card.WhyGone {
				t.Errorf("closed %+v: want gone", c.Closed)
			}
		})
	}
}

// A model with Notifications off has its cards closed for that by the watcher too, and a close that was not finished is
// finished when Grafana sends the notification again.
func TestNotificationsOffIsCheckedFirstAndRetried(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	n.ops = func() Operations {
		o := shopOps()
		o.ModelOff = func(string) bool { return true }
		return o
	}
	if !look(t, n, key) {
		t.Fatal("the card of a model that is off stayed open")
	}
	c, _ := n.messages.Get(key)
	if c.Closed == nil || c.Closed.Why != card.WhyOff {
		t.Fatalf("closed %+v: want off", c.Closed)
	}
	// A close stored but not drawn (a stop, a failed update): the notification that comes again finishes it
	c.Stale = true
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	if code, _ := notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}); code != 204 {
		t.Fatalf("answered %d", code)
	}
	if c, _ := n.messages.Get(key); c.Stale {
		t.Error("the card is still not drawn")
	}
}

// Several teams' cards and a Following copy of one group under the watcher: a lost resolve of a Healthy entity closes
// them all as a recovery; of one that still fails, each as gone, the copy without a line of its own.
func TestALostResolveClosesEveryTeamsCardAndTheFollowingCopy(t *testing.T) {
	for _, tc := range []struct {
		state    string
		recovery bool
	}{{"Healthy", true}, {"Unhealthy", false}} {
		t.Run(tc.state, func(t *testing.T) {
			f := &fakeBot{}
			n, _ := eventsNotifier(t, f)
			n.ops = followOps("")
			graphOf(t, n, tc.state)
			firing := inState("checkout", "firing", "Degraded")
			sendAll(t, n, firing)
			open := n.messages.Open()
			if len(open) != 3 {
				t.Fatalf("open cards: %d, want the owner's, the acting team's and the copy", len(open))
			}
			alertmanagerOf(n).Seen(inState("checkout", "resolved", "Degraded"))
			posts, replies := f.Posts, len(f.Replies)
			for key := range open {
				missedFor(t, n, key, time.Hour)
			}
			for key := range open {
				look(t, n, key)
			}
			for key := range open {
				c, _ := n.messages.Get(key)
				if !c.Resolved {
					t.Fatalf("%s still open", key)
				}
				if tc.recovery && c.Closed != nil {
					t.Errorf("%s closed %+v, want a plain recovery", key, c.Closed)
				}
				if !tc.recovery && (c.Closed == nil || c.Closed.Why != card.WhyGone) {
					t.Errorf("%s closed %+v, want gone", key, c.Closed)
				}
			}
			if f.Posts != posts {
				t.Errorf("a new card was posted")
			}
			if !tc.recovery && len(f.Replies) != replies+2 {
				t.Errorf("replies %d to %d: want one line each, for the owner's and the acting card, not the copy", replies, len(f.Replies))
			}
		})
	}
}

// A muted card and a card with a notification held back are closed by the watcher like any other.
func TestALostResolveClosesAMutedAndAHeldCard(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	graphOf(t, n, "Healthy")
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	if err := n.messages.SetMute(card.GroupKey(firing), records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.Hold(card.GroupKey(firing), firing); err != nil {
		t.Fatal(err)
	}
	alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	missedFor(t, n, key, time.Hour)
	if !look(t, n, key) {
		t.Fatal("the card stayed open")
	}
	if c, _ := n.messages.Get(key); !c.Resolved {
		t.Error("still open")
	}
	if _, ok := n.messages.MuteOf(card.GroupKey(firing), time.Now()); ok {
		t.Error("the until-recovered mute outlived the card")
	}
	if len(n.messages.HeldGroups()) != 0 && len(n.messages.AllHeld()) != 0 {
		t.Errorf("a held notification is left: %v", n.messages.AllHeld())
	}
}

var _ = notifytest.PutCard1
var _ = endings.Paused

// A card whose alert is gone from Grafana stays open while its model can't be read (Azure unreachable): neither a
// recovery nor "gone" is told without knowing the entity's state, and the look is made again.
func TestAGoneAlertStaysOpenWhileTheModelCantBeRead(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	graphOf(t, n, "Healthy")
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, firing)
	key := degradedKey(firing)
	alertmanagerOf(n).Seen(card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	missedFor(t, n, key, time.Hour)
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Azure could not be reached a moment ago", http.StatusInternalServerError)
	}))
	defer down.Close()
	n.pics.Graphs = newHTTPGraphs(down.URL, down.Client())
	if look(t, n, key) {
		t.Fatal("the card was closed without reading the model")
	}
	if c, _ := n.messages.Get(key); c.Resolved || c.Closed != nil {
		t.Errorf("card resolved %v, closed %+v", c.Resolved, c.Closed)
	}
}
