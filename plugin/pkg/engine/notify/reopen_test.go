package notify

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

func readError(status string) card.Payload {
	return card.Payload{Alerts: []card.Alert{{Status: status, Labels: map[string]string{"alertname": "DatasourceError"},
		Annotations: map[string]string{"Error": "failed to retrieve Azure access token"}, StartsAt: time.Now()}}}
}

func repliesText(t *testing.T, f *fakeBot) string {
	t.Helper()
	b, err := json.Marshal(f.Replies)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ageResolve moves the resolve of the group's card back by d.
func ageResolve(t *testing.T, n *Notifier, d time.Duration) {
	t.Helper()
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(readError("firing")))
	c, ok := n.messages.Get(key)
	if !ok || !c.Resolved {
		t.Fatalf("no resolved card %q", key)
	}
	c.At = c.At.Add(-d)
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
}

// The error that fires again within ReopenWithin of its resolve is the same card, back to firing, with a line in its
// thread; later, a new card.
func TestReadErrorReopensItsCardWithinThirtyMinutes(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	sendAll(t, n, readError("firing"), readError("resolved"), readError("firing"))
	if f.Posts != 1 {
		t.Fatalf("%d cards; want the one, reopened (calls %v)", f.Posts, f.Calls)
	}
	if got := repliesText(t, f); !strings.Contains(got, "Grafana reads Azure again") || !strings.Contains(got, "Grafana can't sign in to Azure again") {
		t.Errorf("thread: %s", got)
	}
	last := string(mustJSON(t, f.Updates[len(f.Updates)-1]))
	if !strings.Contains(last, `"name":"ErrorCircle"`) || strings.Contains(last, "Grafana reads Azure again") {
		t.Errorf("the reopened card isn't the firing one: %s", last)
	}
	if c, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.GroupKey(readError("firing")))); c.Resolved {
		t.Error("the record is still resolved")
	}

	// Resolved again and left for more than the window: a new card
	sendAll(t, n, readError("resolved"))
	ageResolve(t, n, ReopenWithin+time.Minute)
	sendAll(t, n, readError("firing"))
	if f.Posts != 2 {
		t.Errorf("%d cards after the window; want a new one", f.Posts)
	}
}

// Whether to reopen is read from the card's record: a second instance on the same state decides the same.
func TestReadErrorReopensAcrossARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	before := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, before)
	f := &fakeBot{}
	sendAll(t, instanceOn(before, f), readError("firing"), readError("resolved"))
	before.Release()

	after := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, after)
	defer after.Release()
	sendAll(t, instanceOn(after, f), readError("firing"))
	if f.Posts != 1 || !strings.Contains(repliesText(t, f), "can't sign in to Azure again") {
		t.Errorf("posts %d, thread %s; want the card reopened", f.Posts, repliesText(t, f))
	}
}

// Someone closed the card with Resolve: the next failure is a new card.
func TestReadErrorDoesNotReopenAClosedCard(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	sendAll(t, n, readError("firing"), readError("resolved"))
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(readError("firing")))
	c, _ := n.messages.Get(key)
	c.Closed = &card.Closed{By: "admin", At: time.Now()}
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	sendAll(t, n, readError("firing"))
	if f.Posts != 2 {
		t.Errorf("%d cards; want a new one", f.Posts)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
