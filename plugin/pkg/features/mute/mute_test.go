package mute

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest/shop"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// fixture is a notifier with the mutes wired as pkg/app wires them, on its state.
type fixture struct {
	n    *notify.Notifier
	m    *Mutes
	am   *notifytest.Alertmanager
	file string
}

// on is the fixture on the state store st, posting through ch.
func on(st *state.Store, ch card.Poster, ops func() notify.Operations) fixture {
	am := notifytest.NewAlertmanager()
	if ops == nil {
		ops = shop.Ops
	}
	n := notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: ch}, State: st, FiringNow: am.Read, Operations: ops})
	m := New(n, EditorsAndAdmins)
	n.Use(notify.Hooks{Rounds: []func(context.Context){m.Round}})
	return fixture{n: n, m: m, am: am}
}

// newFixture is the fixture on a state of its own.
func newFixture(t *testing.T, ch card.Poster) fixture {
	file := filepath.Join(t.TempDir(), "state")
	x := on(state.OpenUnlocked(state.Use(statetest.At(file))), ch, nil)
	x.file = file
	return x
}

func (x fixture) send(t *testing.T, ps ...card.Payload) {
	t.Helper()
	notifytest.Send(t, x.n.HandleNotify, x.am, ps...)
}

var (
	firing    = card.Payload{Alerts: []card.Alert{notifytest.Alert("firing", "Unhealthy")}}
	degraded  = card.Payload{Alerts: []card.Alert{notifytest.Alert("firing", "Degraded")}}
	resolved  = card.Payload{Alerts: []card.Alert{notifytest.Alert("resolved", "Unhealthy")}}
	group     = card.GroupKey(firing)
	inAnHour  = func() time.Time { return time.Now().Add(time.Hour) }
	postCard  = notifytest.PostCard
	putCard1  = notifytest.PutCard1
	mutedText = notifytest.MutedText
)

func TestMuteStopsNewCardsAndReplies(t *testing.T) {
	f := &notifytest.FakeBot{}
	x := newFixture(t, f)
	x.send(t, degraded)

	// Muted for an hour: the card is redrawn with the line and Unmute
	m := records.Mute{Muted: card.Muted{Until: inAnHour(), By: "editor", Reason: "deploying"}, Commitment: "Checkout", Model: "shop"}
	if err := x.m.Set(context.Background(), group, &m); err != nil {
		t.Fatal(err)
	}
	s := notifytest.LastUpdate(t, f)
	for _, want := range []string{mutedText, ` by editor: deploying"`, `"title":"Unmute"`} {
		if !strings.Contains(s, want) {
			t.Errorf("muted card lacks %s:\n%s", want, s)
		}
	}
	// Still updated in place, without thread lines; resolved; no new card for the next incident
	x.send(t, firing, resolved, degraded)
	want := []string{postCard, putCard1, putCard1, putCard1}
	if strings.Join(f.Calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(f.Calls, "\n"), strings.Join(want, "\n"))
	}
	// The resolved card keeps saying it's muted (the timed mute holds), with Unmute in its details
	if s := notifytest.LastUpdate(t, f); !strings.Contains(s, mutedText) || !strings.Contains(s, `"title":"Unmute"`) {
		t.Errorf("resolved muted card:\n%s", s)
	}
	// The mute survives a restart
	again := on(state.OpenUnlocked(state.Use(statetest.At(x.file))), &notifytest.FakeBot{}, nil)
	if got, ok := again.n.Records().MuteOf(group, time.Now()); !ok || got.By != "editor" || got.Reason != "deploying" {
		t.Errorf("after a restart: %+v, %v", got, ok)
	}
	// Once it has ended (checked when deciding to post), the next incident posts a new card
	m.Until = time.Now().Add(-time.Minute)
	if err := x.n.Records().SetMute(group, m); err != nil {
		t.Fatal(err)
	}
	f.Calls = nil
	x.send(t, firing)
	if len(f.Calls) != 1 || f.Calls[0] != postCard {
		t.Errorf("after the mute: %v, want a new card", f.Calls)
	}
}

func TestMuteUntilItRecovers(t *testing.T) {
	f := &notifytest.FakeBot{}
	x := newFixture(t, f)
	x.send(t, firing)
	if err := x.m.Set(context.Background(), group, &records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if s := notifytest.LastUpdate(t, f); !strings.Contains(s, `"text":"Muted until it recovers by editor"`) {
		t.Errorf("muted card:\n%s", s)
	}
	// The resolve ends it: the card shows it recovered without the line, and the thread gets "recovered"
	f.Calls = nil
	x.send(t, resolved)
	if s := notifytest.LastUpdate(t, f); strings.Contains(s, "Muted") || strings.Contains(s, "Unmute") {
		t.Errorf("recovered card still muted:\n%s", s)
	}
	if strings.Join(f.Calls, "\n") != putCard1+"\n"+notifytest.ReplyTo1 {
		t.Errorf("calls: %v; want the update and its thread line", f.Calls)
	}
	if _, ok := x.n.Records().MuteOf(group, time.Now()); ok {
		t.Error("the mute outlived the recovery")
	}
	f.Calls = nil
	x.send(t, firing)
	if len(f.Calls) != 1 || f.Calls[0] != postCard {
		t.Errorf("next incident: %v, want a new card", f.Calls)
	}
}

func TestExpiredMutesRedrawTheCard(t *testing.T) {
	f := &notifytest.FakeBot{}
	x := newFixture(t, f)
	x.send(t, firing)
	if err := x.n.Records().SetMute(group, records.Mute{Muted: card.Muted{Until: time.Now().Add(-time.Second), By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	x.m.Round(context.Background())
	if s := notifytest.LastUpdate(t, f); strings.Contains(s, "Muted") || !strings.Contains(s, `"title":"Mute"`) {
		t.Errorf("card after the mute ended:\n%s", s)
	}
	if len(x.n.Records().AllMutes()) != 0 {
		t.Error("the ended mute is still stored")
	}
}

func TestMuteHoldsBackAnIncidentUntilItEnds(t *testing.T) {
	f := &notifytest.FakeBot{}
	x := newFixture(t, f)
	x.send(t, firing, resolved)
	if err := x.n.Records().SetMute(group, records.Mute{Muted: card.Muted{Until: inAnHour(), By: "editor"}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// A new incident while muted: no card, held back
	f.Calls = nil
	x.send(t, firing)
	if len(f.Calls) != 0 {
		t.Fatalf("calls while muted: %v", f.Calls)
	}
	// Unmuted: posted now, as it still fires; the resolved card redrawn without the mute first
	if err := x.m.Set(context.Background(), group, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.Calls, "\n") != putCard1+"\n"+postCard {
		t.Errorf("after unmuting: %v, want the held-back card posted", f.Calls)
	}

	// The same through the mute running out; a held-back incident that resolved meanwhile isn't posted
	x.send(t, resolved)
	for _, tc := range []struct {
		name    string
		notices []card.Payload
		want    int
	}{{"still firing", []card.Payload{firing}, 1}, {"resolved meanwhile", []card.Payload{firing, resolved}, 0}} {
		if err := x.n.Records().SetMute(group, records.Mute{Muted: card.Muted{Until: inAnHour(), By: "editor"}, At: time.Now()}); err != nil {
			t.Fatal(err)
		}
		f.Calls = nil
		x.send(t, tc.notices...)
		stored, _ := x.n.Records().MuteOf(group, time.Now())
		stored.Until = time.Now().Add(-time.Second)
		if err := x.n.Records().SetMute(group, stored); err != nil {
			t.Fatal(err)
		}
		x.m.Round(context.Background())
		if posts := notifytest.Count(f.Calls, postCard); posts != tc.want {
			t.Errorf("%s: calls %v, want %d new card(s)", tc.name, f.Calls, tc.want)
		}
		x.send(t, resolved)
	}
}

func TestMuteWhileNotificationsAreOffIsOnlyRecorded(t *testing.T) {
	f := &notifytest.FakeBot{}
	x := newFixture(t, f)
	x.send(t, firing)
	off := on(state.OpenUnlocked(state.Use(statetest.At(x.file))), f, func() notify.Operations { return notify.Operations{} })
	f.Calls = nil
	if err := off.m.Set(context.Background(), group, &records.Mute{Muted: card.Muted{Until: inAnHour(), By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 0 {
		t.Errorf("mute while off: %v, want no update", f.Calls)
	}
	if _, ok := off.n.Records().MuteOf(group, time.Now()); !ok {
		t.Error("the mute wasn't recorded")
	}
}

// The plugin may stop at any moment: a mute that ran out while it was stopped is finished by the next instance.
func TestAMuteThatRanOutWhileStoppedIsFinishedOnStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	before := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, before)
	x := on(before, &notifytest.FakeBot{}, nil)
	if err := x.m.Set(context.Background(), group, &records.Mute{Muted: card.Muted{By: "editor", Until: inAnHour()}, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	x.send(t, firing) // held by the mute: kept by its keys only
	if b := stateTextOf(t, file); strings.Contains(b, `"alerts"`) {
		t.Errorf("a held notification is stored whole: %s", b)
	}
	m, _ := x.n.Records().MuteOf(group, time.Now())
	m.Until = time.Now().Add(-time.Minute)
	_ = x.n.Records().SetMute(group, m)
	before.Release()

	after := state.Open(state.Use(statetest.At(file)))
	f := &notifytest.FakeBot{}
	y := on(after, f, nil)
	y.am.Seen(firing)
	statetest.Holding(t, after)
	y.m.Round(context.Background())
	if notifytest.Count(f.Calls, postCard) != 1 || len(y.n.Records().AllMutes()) != 0 {
		t.Errorf("calls = %v, mutes %v; want the held card posted and the mute gone", f.Calls, y.n.Records().AllMutes())
	}
	after.Release()
}
