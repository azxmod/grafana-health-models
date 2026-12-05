package notify

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// Closing a card with Resolve ends its "until it recovers" mute and drops what the mute held: nothing else would.
func TestResolveEndsAnUntilItRecoversMute(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.signer = card.NewSigner("s")
	firing := notifytest.On("checkout", "firing", "Unhealthy")
	sendAll(t, n, firing)
	group := card.GroupKey(firing)
	key := records.CardKeyOf(card.KindTeams, group)
	rec, _ := n.messages.Get(key)
	claims := card.Claims{Key: key, Ref: rec.Ref}
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{By: "alice"}, Held: &records.HeldRef{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Close(context.Background(), claims, "alice", false); err != nil {
		t.Fatal(err)
	}
	if len(n.messages.AllMutes()) != 0 {
		t.Errorf("mutes after Resolve = %v, want none", n.messages.AllMutes())
	}
	// A timed mute runs its time
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{Until: time.Now().Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Close(context.Background(), claims, "alice", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.messages.MuteOf(group, time.Now()); !ok {
		t.Error("Resolve ended a timed mute")
	}
}

// Without the card's record (lost, or never kept) the mute of the Resolve link's group ends too.
func TestResolveWithoutARecordEndsItsMute(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.signer = card.NewSigner("s")
	group := card.GroupKey(notifytest.On("checkout", "firing", "Unhealthy"))
	if err := n.messages.SetMute(group, records.Mute{Muted: card.Muted{By: "alice"}}); err != nil {
		t.Fatal(err)
	}
	key := records.CardKeyOf(card.KindTeams, group)
	// The message is not in the fake channel, so the replacement card fails; the mute ends before it
	_, _ = n.Close(context.Background(), card.Claims{Key: key, Ref: card.Ref{Kind: card.KindTeams}}, "alice", false)
	if len(n.messages.AllMutes()) != 0 {
		t.Errorf("mutes = %v, want none", n.messages.AllMutes())
	}
}

// A mute nothing will end: its cards are all resolved, or its card was pruned and nothing is held. An open card, a
// held notification, a post under way and a timed mute keep theirs.
func TestOrphanMutes(t *testing.T) {
	r := newRecords(t.TempDir())
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	mute := func(g string, at time.Time, held *records.HeldRef, until time.Time) {
		if err := r.SetMute(g, records.Mute{Muted: card.Muted{Until: until}, At: at, Held: held}); err != nil {
			t.Fatal(err)
		}
	}
	put := func(g string, resolved bool) {
		if err := r.Put(records.CardKeyOf(card.KindTeams, g), records.Card{Resolved: resolved, At: now}); err != nil {
			t.Fatal(err)
		}
	}
	mute("closed", old, nil, time.Time{})
	put("closed", true)
	mute("open", old, nil, time.Time{})
	put("open", false)
	mute("pruned", old, nil, time.Time{})
	mute("fresh", now, nil, time.Time{})
	mute("held", old, &records.HeldRef{}, time.Time{})
	mute("timed", old, nil, now.Add(time.Hour))
	put("timed", true)
	mute("posting", old, nil, time.Time{})
	if err := r.Intend(records.CardKeyOf(card.KindTeams, "posting"), "firing"); err != nil {
		t.Fatal(err)
	}
	got := r.OrphanMutes(now, 0)
	if len(got) != 2 || got["closed"].At.IsZero() || got["pruned"].At.IsZero() {
		t.Errorf("orphans = %v, want closed and pruned", got)
	}
}

// Forgetting a gone team or model takes its mutes, held notifications and windows, and no one else's.
func TestForgetTeamsAndModels(t *testing.T) {
	r := newRecords(t.TempDir())
	shop := card.TeamGroup("7", card.GroupKey(notifytest.On("checkout", "firing", "Unhealthy")))
	other := card.TeamGroup("8", "/m/other|web")
	copied := card.TeamGroup(card.FollowTeam("7"), "/m/other|web")
	for _, g := range []string{shop, other, copied} {
		if err := r.SetMute(g, records.Mute{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.ForgetTeams("7"); err != nil {
		t.Fatal(err)
	}
	if m := r.AllMutes(); len(m) != 1 {
		t.Errorf("after team 7: %v, want only team 8's", m)
	}
	if _, ok := r.AllMutes()[other]; !ok {
		t.Error("another team's mute went")
	}
	w := records.Window{}
	w.ID, w.End, w.Targets = "w1", time.Now().Add(time.Hour), []maintenance.Target{{ModelID: "/m/other"}}
	if err := r.PutWindow(w); err != nil {
		t.Fatal(err)
	}
	same := func(id string) bool { return id == "/m/other" }
	if _, removed := r.WindowsForgetting(same); len(removed) != 1 || len(r.AllWindows()) != 1 {
		t.Fatalf("WindowsForgetting: %d would go, %d windows kept meanwhile", len(removed), len(r.AllWindows()))
	}
	if err := r.ForgetModel(same); err != nil {
		t.Fatal(err)
	}
	if len(r.AllMutes()) != 0 || len(r.AllWindows()) != 0 {
		t.Errorf("after the model: %v, %v", r.AllMutes(), r.AllWindows())
	}
}
