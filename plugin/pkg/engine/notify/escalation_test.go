package notify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// graphOf points the notifier at a model whose Checkout entity is in the given state.
func graphOf(t *testing.T, n *Notifier, entity string) {
	t.Helper()
	state := "Unhealthy"
	srv := httptest.NewServer(graphHandlerOf(&state, new(int), &entity))
	t.Cleanup(srv.Close)
	n.pics.Graphs = newHTTPGraphs(srv.URL, srv.Client())
}

// recoveredEntity is graphOf for an entity that has recovered: its resolve is a real one.
func recoveredEntity(t *testing.T, n *Notifier) { graphOf(t, n, "Healthy") }

// holdingNotifier is a notifier on a model whose entity (Checkout) fails in the graph, with the events written.
func holdingNotifier(t *testing.T) (*Notifier, *fakeBot, *alertevents.Memory) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	graphOf(t, n, "Unhealthy")
	return n, f, mem
}

func threadOf(f *fakeBot) string {
	b, _ := json.Marshal(f.Replies)
	return string(b)
}

func degradedKey(p card.Payload) string { return records.CardKeyOf(card.KindTeams, card.GroupKey(p)) }

// Degraded to Unhealthy where the source resolves the Degraded alert before it raises the Unhealthy one: the resolve
// alone is held (the entity still fails), and the alert that follows is the escalation it is, with no recovery on the
// card, in its thread or in its events.
func TestEscalationIsNotARecovery(t *testing.T) {
	n, f, mem := holdingNotifier(t)
	degraded := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	if code, _ := notifyCall(t, n, degraded); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	key := degradedKey(degraded)
	calls := len(f.Calls)

	if code, _ := notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}}); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	if len(f.Calls) != calls {
		t.Fatalf("the held resolve reached the chat: %v", f.Calls[calls:])
	}
	if c, _ := n.messages.Get(key); c.Resolved || c.Timeline.ResolveHeld.IsZero() || len(c.Timeline.ResolveAlerts) != 1 {
		t.Fatalf("the card isn't open with a held resolve: %+v", c)
	}

	unhealthy := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if code, _ := notifyCall(t, n, unhealthy); code != http.StatusNoContent {
		t.Fatalf("answered %d", code)
	}
	c, _ := n.messages.Get(key)
	if c.Resolved || !c.Timeline.ResolveHeld.IsZero() || len(c.Timeline.ResolveAlerts) != 0 || f.Posts != 1 {
		t.Errorf("resolved %v, held %v, %d posts: the escalation reopened or replaced the card", c.Resolved, c.Timeline.ResolveHeld, f.Posts)
	}
	if got := threadOf(f); strings.Contains(got, "Healthy") || !strings.Contains(got, "Unhealthy") {
		t.Errorf("the thread says: %s", got)
	}
	if got := of(mem, alertevents.Recovered); len(got) != 0 {
		t.Errorf("a recovery in the events while the resolve was held: %v", kinds(mem))
	}
}

// A resolve of an entity that is healthy again is a real one, and so is one the model can't be read for.
func TestResolveIsNotHeldWhenTheEntityRecoveredOrTheGraphFails(t *testing.T) {
	for name, setup := range map[string]func(*testing.T, *Notifier){
		"healthy": recoveredEntity,
		"error": func(t *testing.T, n *Notifier) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
			t.Cleanup(srv.Close)
			n.pics.Graphs = newHTTPGraphs(srv.URL, srv.Client())
		},
	} {
		t.Run(name, func(t *testing.T) {
			n, f, mem := holdingNotifier(t)
			degraded := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
			notifyCall(t, n, degraded)
			setup(t, n)
			notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
			if c, _ := n.messages.Get(degradedKey(degraded)); !c.Resolved || !c.Timeline.ResolveHeld.IsZero() {
				t.Errorf("the card isn't closed: %+v", c)
			}
			if !strings.Contains(threadOf(f), "Healthy") || len(of(mem, alertevents.Recovered)) != 1 {
				t.Errorf("no recovery: %s %v", threadOf(f), kinds(mem))
			}
		})
	}
}

// A held resolve that no alert follows closes the card when the grace is over, with the end time of the resolve and one
// recovery event; before that nothing is said.
func TestHeldResolveClosesTheCardAfterTheGrace(t *testing.T) {
	n, f, mem := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	resolve := card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}}
	ended := time.Now().Add(-time.Minute).Truncate(time.Second)
	resolve.Alerts[0].EndsAt = ended
	notifyCall(t, n, resolve)
	key := degradedKey(firing)

	n.check(t.Context(), key) // within the grace: nothing
	if c, _ := n.messages.Get(key); c.Resolved {
		t.Fatal("closed within the grace")
	}
	if len(of(mem, alertevents.Recovered)) != 0 {
		t.Fatal("a recovery while the resolve was held")
	}
	recoveredEntity(t, n) // it recovered while the resolve was held
	ageHold(t, n, key)
	n.check(t.Context(), key)
	c, _ := n.messages.Get(key)
	if !c.Resolved || !c.Timeline.ResolveHeld.IsZero() || len(c.Timeline.ResolveAlerts) != 0 {
		t.Errorf("not closed after the grace: %+v", c)
	}
	if !strings.Contains(threadOf(f), "Healthy") {
		t.Errorf("no recovery in the thread: %s", threadOf(f))
	}
	rec := of(mem, alertevents.Recovered)
	if len(rec) != 1 || !rec[0].At.Equal(ended) {
		t.Errorf("recovered events %+v, want one at %v", rec, ended)
	}
}

func ageHold(t *testing.T, n *Notifier, key string) {
	t.Helper()
	c, _ := n.messages.Get(key)
	tl := c.Timeline.Clone()
	tl.ResolveHeld = time.Now().Add(-resolveGrace - time.Minute)
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
}

// failingBot is a bot whose card updates fail while fail is set.
type failingBot struct {
	*fakeBot
	fail bool
}

func (b *failingBot) Update(ctx context.Context, ref card.Ref, msg card.Notice) error {
	if b.fail {
		return errors.New("the chat is down")
	}
	return b.fakeBot.Update(ctx, ref, msg)
}

// A close that fails leaves the hold, so the next round tries again.
func TestFailedCloseOfAHeldResolveIsTriedAgain(t *testing.T) {
	n, f, _ := holdingNotifier(t)
	down := &failingBot{fakeBot: f}
	n.channels[card.KindTeams] = down
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
	key := degradedKey(firing)
	recoveredEntity(t, n)
	ageHold(t, n, key)

	down.fail = true
	n.check(t.Context(), key)
	if c, _ := n.messages.Get(key); c.Resolved || c.Timeline.ResolveHeld.IsZero() {
		t.Fatalf("the hold is gone after a failed close: %+v", c)
	}
	down.fail = false
	n.check(t.Context(), key)
	if c, _ := n.messages.Get(key); !c.Resolved {
		t.Errorf("not closed by the retry: %+v", c)
	}
}

// An alert that comes while the kept resolve is being sent ends the hold: the close is dropped, the card goes on.
func TestKeptResolveIsDroppedWhenAnAlertOvertookIt(t *testing.T) {
	n, f, _ := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
	key := degradedKey(firing)
	c, _ := n.messages.Get(key)
	held := c.Timeline.ResolveHeld

	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}) // the escalation
	calls := len(f.Calls)
	resolve := card.Payload{Status: "resolved", Alerts: []card.Alert{alert("resolved", "Degraded")}}
	if err := n.send(context.WithValue(t.Context(), heldCtx{}, held), resolve, card.GraphImage{}, nil); err != nil {
		t.Fatal(err)
	}
	if c, _ := n.messages.Get(key); c.Resolved || len(f.Calls) != calls {
		t.Errorf("the stale resolve closed the card: resolved %v, calls %v", c.Resolved, f.Calls[calls:])
	}
}

// A card posted to the owner, the team that acts and the team that follows is held and closed as one: every card of
// the group, the copy too.
func TestHeldResolveClosesEveryCardOfTheGroup(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = followOps("")
	graphOf(t, n, "Unhealthy")
	degraded := inState("checkout", "firing", "Degraded")
	notifyCall(t, n, degraded)
	keys := n.messages.Open()
	if len(keys) < 2 {
		t.Fatalf("%d open cards, want the acting card and the copy", len(keys))
	}
	notifyCall(t, n, inState("checkout", "resolved", "Degraded"))
	for key := range n.messages.Open() {
		c, _ := n.messages.Get(key)
		if c.Resolved || c.Timeline == nil {
			t.Fatalf("card %s closed by the held resolve", key)
		}
	}
	recoveredEntity(t, n)
	for key := range keys {
		if isCopyKey(key) {
			continue
		}
		ageHold(t, n, key)
		n.check(t.Context(), key)
	}
	if left := len(n.messages.Open()); left != 0 {
		t.Errorf("%d cards still open after the close", left)
	}
}

// Resolving by hand while the resolve is held closes the card at once; the watcher closes nothing a second time.
func TestManualResolveEndsAHeldResolve(t *testing.T) {
	n, _, mem := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
	key := degradedKey(firing)
	c, _ := n.messages.Get(key)
	if _, err := n.CloseWithReason(t.Context(), card.Claims{Key: key, Ref: c.Ref}, "bea", "fixed"); err != nil {
		t.Fatal(err)
	}
	ageHold(t, n, key)
	n.check(t.Context(), key)
	if c, _ := n.messages.Get(key); c.Closed == nil || !c.Resolved {
		t.Errorf("the card isn't closed by hand: %+v", c)
	}
	if len(of(mem, alertevents.Recovered)) != 0 || len(of(mem, alertevents.Resolved)) != 1 {
		t.Errorf("events: %v", kinds(mem))
	}
}

// A held resolve that no alert follows, while the entity still fails, is an alert that was removed (the entity has none
// for its state any more): the card closes for that, never as recovered, in its thread and its events. When the same
// alert comes back and nothing recovered in between, it goes on on the same card.
func TestHeldResolveOfAnEntityThatStillFailsClosesAsAnAlertRemoved(t *testing.T) {
	n, f, mem := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	key := degradedKey(firing)
	ageHold(t, n, key)
	n.check(t.Context(), key)
	c, _ := n.messages.Get(key)
	if !c.Resolved || c.Closed == nil || c.Closed.Why != card.WhyNoAlert || !c.Timeline.ResolveHeld.IsZero() {
		t.Fatalf("not closed for the removed alert: %+v", c)
	}
	if got := threadOf(f); !strings.Contains(got, "No alert for its state") || strings.Contains(got, "Healthy") {
		t.Errorf("the thread says: %s", got)
	}
	if len(of(mem, alertevents.Recovered)) != 0 || len(of(mem, alertevents.Closed)) != 1 {
		t.Errorf("events: %v; want a closing and no recovery", kinds(mem))
	}
	// The alert comes back with nothing recovered: the same card
	notifyCall(t, n, firing)
	if c, _ := n.messages.Get(key); c.Resolved || f.Posts != 1 {
		t.Errorf("the returning alert didn't continue the card: resolved %v, %d posts", c.Resolved, f.Posts)
	}
}

// A model that can't be read when the grace is over leaves the held resolve as it is: no false recovery, asked again.
func TestHeldResolveIsKeptWhenTheModelCannotBeReadAtTheGrace(t *testing.T) {
	n, _, mem := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
	key := degradedKey(firing)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	t.Cleanup(srv.Close)
	n.pics.Graphs = newHTTPGraphs(srv.URL, srv.Client())
	ageHold(t, n, key)
	n.check(t.Context(), key)
	if c, _ := n.messages.Get(key); c.Resolved || c.Timeline.ResolveHeld.IsZero() || len(of(mem, alertevents.Recovered)) != 0 {
		t.Errorf("the card was closed without knowing: %+v", c)
	}
}

// A severity is a label of the alert, so a changed severity is a new alert after the resolve of the old one: the same
// wait as an escalation, and the card goes on, with the new severity, not as a recovery and a new card.
func TestSeverityChangeOfAFiringEntityKeepsTheCard(t *testing.T) {
	n, f, mem := holdingNotifier(t)
	was := alert("firing", "Unhealthy")
	was.Labels["severity"] = "Sev2"
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{was}})
	key := degradedKey(card.Payload{Alerts: []card.Alert{was}})
	old := alert("resolved", "Unhealthy")
	old.Labels["severity"] = "Sev2"
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{old}})
	now := alert("firing", "Unhealthy")
	now.Labels["severity"] = "Sev0"
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{now}})
	c, _ := n.messages.Get(key)
	if c.Resolved || f.Posts != 1 || !c.Timeline.ResolveHeld.IsZero() {
		t.Fatalf("resolved %v, %d posts, hold %v: the card didn't go on", c.Resolved, f.Posts, c.Timeline.ResolveHeld)
	}
	if lead, _ := c.Payload.Lead(); lead.Labels["severity"] != "Sev0" {
		t.Errorf("the card keeps severity %s, want Sev0", lead.Labels["severity"])
	}
	if len(of(mem, alertevents.Recovered)) != 0 || strings.Contains(threadOf(f), "Healthy") {
		t.Errorf("a recovery for a severity change: %s %v", threadOf(f), kinds(mem))
	}
}

// A model that stays unreadable for an hour past the hold doesn't leave the card open for ever: it closes as gone. The
// hold is counted from the record, so a restart doesn't start it again.
func TestHeldResolveOfAnUnreadableModelClosesAsGoneAfterTheLimit(t *testing.T) {
	n, f, mem := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
	key := degradedKey(firing)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	t.Cleanup(srv.Close)
	n.pics.Graphs = newHTTPGraphs(srv.URL, srv.Client())
	ageHold(t, n, key) // past the grace, within the limit
	n.check(t.Context(), key)
	if c, _ := n.messages.Get(key); c.Resolved {
		t.Fatal("closed within the limit")
	}
	c, _ := n.messages.Get(key)
	tl := c.Timeline.Clone()
	tl.ResolveHeld = time.Now().Add(-unreadableLimit - time.Minute)
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	n.check(t.Context(), key)
	c, _ = n.messages.Get(key)
	if !c.Resolved || c.Closed == nil || c.Closed.Why != card.WhyGone {
		t.Fatalf("not closed as gone: %+v", c)
	}
	if strings.Contains(threadOf(f), "Healthy") || len(of(mem, alertevents.Recovered)) != 0 {
		t.Errorf("a recovery for a card nobody could read: %s %v", threadOf(f), kinds(mem))
	}
}

// An alert that arrives while the entity is being read ends the hold: the close that read it leaves the live card alone.
func TestCloseOfAHeldResolveLeavesACardAnAlertContinuedMeanwhile(t *testing.T) {
	n, f, _ := holdingNotifier(t)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	notifyCall(t, n, firing)
	notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("resolved", "Degraded")}})
	key := degradedKey(firing)
	ageHold(t, n, key)
	state, entity, once := "Unhealthy", "Unhealthy", false
	inner := graphHandlerOf(&state, new(int), &entity)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !once {
			once = true
			notifyCall(t, n, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}) // the escalation, during the read
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	n.pics.Graphs = newHTTPGraphs(srv.URL, srv.Client())
	n.check(t.Context(), key)
	c, _ := n.messages.Get(key)
	if c.Resolved || c.Closed != nil || f.Posts != 1 {
		t.Errorf("the live card was closed or replaced: resolved %v, closed %+v, %d posts", c.Resolved, c.Closed, f.Posts)
	}
}
