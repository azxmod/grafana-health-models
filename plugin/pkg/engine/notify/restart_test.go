package notify

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// The plugin may stop at any moment: these start a second instance (a restart, a settings save) on the first one's
// state.

// instanceOn is a notifier on the state, as the app makes one per instance, with the Teams bot f.
func instanceOn(st *state.Store, f *fakeBot) *Notifier {
	return &Notifier{channels: map[string]card.Poster{card.KindTeams: f}, messages: records.New(st), ops: shopOps}
}

func TestAStopBetweenIntentAndReferenceIsKnownOnStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	before := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, before)
	n := instanceOn(before, &fakeBot{})
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(p))
	// The intent is written, the post goes out, and the plugin stops before the reference is kept
	if err := n.messages.Intend(key, card.Phase(p)); err != nil {
		t.Fatal(err)
	}
	if b := kindText(t, file, "intent"); !strings.Contains(b, "intent|teams|") {
		t.Fatalf("the intent isn't in the file: %s", b)
	}
	before.Release()

	after := state.Open(state.Use(statetest.At(file)))
	f := &fakeBot{}
	n2 := instanceOn(after, f)
	statetest.Holding(t, after)
	if b := kindText(t, file, "intent"); strings.Contains(b, "intent|teams|") {
		t.Errorf("the intent is still pending: %s", b)
	}
	// The next notification posts a card (the one possible duplicate), and keeps its reference: the one after updates it
	sendAll(t, n2, p, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	if len(f.Calls) < 2 || f.Calls[0] != notifytest.PostCard || f.Calls[1] != notifytest.PutCard1 || f.Posts != 1 {
		t.Errorf("calls = %v; want one card, then its update", f.Calls)
	}
	after.Release()
}

func TestOnlyTheHolderPostsAndTheNextOneUpdatesItsCard(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	old, next := state.Open(state.Use(statetest.At(file))), state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, old)
	fOld, fNext := &fakeBot{}, &fakeBot{}
	nOld, nNext := instanceOn(old, fOld), instanceOn(next, fNext)
	took := make(chan error, 1)
	go func() { took <- next.Run(context.Background()) }()

	// A settings save: the new instance runs next to the old one for 5 s. The old one posts the card
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Degraded")}}
	sendAll(t, nOld, firing)
	// The new one may not act: no work begins, and a notification it got anyway posts nothing
	if _, err := next.Begin(); err == nil {
		t.Error("the instance without the lock may work")
	}
	if err := nNext.send(context.Background(), card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}, card.GraphImage{}, nil); err == nil {
		t.Error("the instance without the lock posted")
	}
	if len(fNext.Calls) != 0 {
		t.Fatalf("calls by the new instance: %v", fNext.Calls)
	}
	// The old one is disposed; the new one takes over and updates the old one's card
	old.Release()
	if err := <-took; err != nil {
		t.Fatal(err)
	}
	sendAll(t, nNext, card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}})
	if len(fOld.Calls) != 1 || fOld.Calls[0] != notifytest.PostCard {
		t.Errorf("old instance: %v", fOld.Calls)
	}
	if len(fNext.Calls) == 0 || fNext.Calls[0] != notifytest.PutCard1 || fNext.Posts != 0 {
		t.Errorf("new instance: %v; want the update of the card, no second card", fNext.Calls)
	}
	next.Release()
}

func TestCardsKeepACompactNotification(t *testing.T) {
	p := card.Payload{Status: "firing", ExternalURL: "https://grafana/", Alerts: []card.Alert{alert("firing", "Degraded"), alert("firing", "Unhealthy")}}
	p.Alerts[1].Labels["__alert_rule_uid__"] = "x"
	p.Alerts[1].Annotations = map[string]string{"description": strings.Repeat("long ", 100), "Error": "boom"}
	c := records.CompactPayload(p)
	lead, _ := c.Lead()
	if len(c.Alerts) != 1 || lead.Labels["state"] != "Unhealthy" || lead.Labels["__alert_rule_uid__"] != "" ||
		len(lead.Annotations) != 1 || lead.Annotations["Error"] != "boom" || c.ExternalURL != p.ExternalURL {
		t.Errorf("compact = %+v", c)
	}
	if card.Phase(c) != card.Phase(p) || card.GroupKey(c) != card.GroupKey(p) {
		t.Error("the compact notification is another card")
	}
}

// What still fires is read among the alerts of the app's own rules: "can't read Azure" by any other rule is not ours.

// A resolved card shows the cause it had while it fired, from the stored record: a second instance (a restart) that
// never saw the firing notification draws it.
func TestResolvedCardKeepsItsCauseAcrossARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	before := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, before)
	n := instanceOn(before, &fakeBot{})
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	alertmanagerOf(n).Seen(firing)
	if err := n.send(context.Background(), firing, card.GraphImage{Cause: "Cause: Web frontend"}, nil); err != nil {
		t.Fatal(err)
	}
	before.Release()

	after := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, after)
	f := &fakeBot{}
	n2 := instanceOn(after, f)
	sendAll(t, n2, card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}})
	if len(f.Updates) == 0 {
		t.Fatal("the card was not updated")
	}
	b, _ := json.Marshal(f.Updates[len(f.Updates)-1])
	if !strings.Contains(string(b), `"text":"Cause: Web frontend"`) {
		t.Errorf("the resolved card lacks the cause it had: %s", b)
	}
	after.Release()
}
