package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// failingUpdate is the bot whose next update fails, as a stop or an outage between the record and the redraw would.
type failingUpdate struct {
	*fakeBot
	fail bool
}

func (w *failingUpdate) Update(ctx context.Context, ref card.Ref, n card.Notice) error {
	if w.fail {
		w.fail = false
		return errors.New("the chat is not answering")
	}
	return w.fakeBot.Update(ctx, ref, n)
}

// A reopen records the card open and stale before it redraws: when the redraw fails, the record is an open stale card
// the watcher draws again, and the thread still says the error is back.
func TestReopenIsRecordedBeforeItIsDrawn(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	w := &failingUpdate{fakeBot: f}
	n.channels[card.KindTeams] = w
	sendAll(t, n, readError("firing"), readError("resolved"))
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(readError("firing")))

	w.fail = true
	if err := n.send(context.Background(), readError("firing"), card.GraphImage{}, nil); err == nil {
		t.Fatal("the failed redraw was not reported")
	}
	c, _ := n.messages.Get(key)
	if c.Resolved || !c.Stale {
		t.Fatalf("record after the failed redraw: resolved %v, stale %v; want open and stale", c.Resolved, c.Stale)
	}
	if _, stale := n.messages.StaleCards()[key]; !stale {
		t.Fatal("the watcher doesn't see the card as stale")
	}
	n.redrawStale(context.Background())
	if c, _ := n.messages.Get(key); c.Stale {
		t.Error("the watcher left the card stale")
	}
	if last := string(mustJSON(t, f.Updates[len(f.Updates)-1])); !strings.Contains(last, `"name":"ErrorCircle"`) {
		t.Errorf("the redrawn card isn't the firing one: %s", last)
	}
	// Grafana sends it again
	sendAll(t, n, readError("firing"))
	if f.Posts != 1 || !strings.Contains(repliesText(t, f), "Grafana can't sign in to Azure again") {
		t.Errorf("posts %d, thread %s", f.Posts, repliesText(t, f))
	}
}

// The thread says "again" only for the cause the card had; another cause is said as it is.
func TestReopenSaysAgainOnlyForTheSameCause(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	other := readError("firing")
	other.Alerts[0].Annotations["Error"] = "dial tcp: lookup management.azure.com: no such host"
	sendAll(t, n, readError("firing"), readError("resolved"), other)
	got := repliesText(t, f)
	if f.Posts != 1 || !strings.Contains(got, `"text":"Grafana can't reach Azure"`) || strings.Contains(got, "can't reach Azure again") {
		t.Errorf("posts %d, thread %s", f.Posts, got)
	}
}

// A timed mute on the group still holds when the card reopens: the open card is updated in place, nothing is posted
// and the thread stays quiet.
func TestReopenedCardUnderAMuteIsUpdatedWithoutAReply(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	sendAll(t, n, readError("firing"), readError("resolved"))
	if err := n.messages.SetMute(card.GroupKey(readError("firing")), records.Mute{Muted: card.Muted{By: "editor", Until: time.Now().Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	replies := len(f.Replies)
	sendAll(t, n, readError("firing"))
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(readError("firing")))
	if c, _ := n.messages.Get(key); c.Resolved {
		t.Error("the card was not reopened")
	}
	if f.Posts != 1 || len(f.Replies) != replies {
		t.Errorf("posts %d, replies %d (was %d); want the card updated, no reply", f.Posts, len(f.Replies), replies)
	}
	if last := string(mustJSON(t, f.Updates[len(f.Updates)-1])); !strings.Contains(last, "Muted until") {
		t.Errorf("the reopened card lacks the muted line: %s", last)
	}
}

// The reopened card keeps what it mentioned and mentions no one again: it is one incident.
func TestReopenedCardMentionsNoOneAgain(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = mentionOps()
	ctx := context.Background()
	send := func(p card.Payload) {
		t.Helper()
		if err := n.send(ctx, p, card.GraphImage{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("7", card.GroupKey(readError("firing"))))
	send(readError("firing"))
	c, ok := n.messages.Get(key)
	if !ok || c.Timeline == nil {
		t.Fatal("no card")
	}
	tl := c.Timeline.Clone()
	tl.Told, tl.Notified = []string{"t-oncall|Unhealthy"}, []card.Tag{{ID: "t-oncall", Name: "oncall"}}
	c.Timeline = tl
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	send(readError("resolved"))
	send(readError("firing"))
	c, _ = n.messages.Get(key)
	if c.Resolved || c.Timeline == nil || tagNames(c.Timeline.Notified) != "oncall" || len(c.Timeline.Told) != 1 {
		t.Errorf("the reopened card's mentions: %+v", c.Timeline)
	}
	for _, tags := range f.ReplyTags {
		if len(tags) > 0 {
			t.Errorf("a reply mentioned %v", tags)
		}
	}
	if f.Posts != 1 {
		t.Errorf("posts %d", f.Posts)
	}
}
