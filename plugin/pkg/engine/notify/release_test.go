package notify

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

func TestRedrawLeavesCardsStoredWithoutImages(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	sendAll(t, n, p)
	key := records.CardKeyOf(card.KindTeams, card.GroupKey(p))
	c, _ := n.messages.Get(key)
	c.Images = nil // stored before the images were kept
	if err := n.messages.Put(key, c); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.SetMute(card.GroupKey(p), records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	f.Calls = nil
	if err := n.Redraw(context.Background(), card.GroupKey(p)); err != nil {
		t.Fatal(err)
	}
	if len(f.Calls) != 0 {
		t.Errorf("calls: %v; want no redraw that would drop its graph", f.Calls)
	}
}

func TestRedrawUsesTheStoredImages(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.pics.Images = fakeUploads{}
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.send(context.Background(), p, card.GraphImage{Dark: "https://img/c/d.png"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.SetMute(card.GroupKey(p), records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if err := n.Redraw(context.Background(), card.GroupKey(p)); err != nil {
		t.Fatal(err)
	}
	// Redrawn from the stored images, not rendered again
	if s := notifytest.LastUpdate(t, f); !strings.Contains(s, "https://img/c/d.png") || !strings.Contains(s, "Muted until it recovers") {
		t.Errorf("redrawn card:\n%s", s)
	}
}

func TestAMutedNotificationWithoutAnOpenCardIsNotDrawn(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	firing := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	resolved := card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}
	sendAll(t, n, firing, resolved)
	if err := n.messages.SetMute(card.GroupKey(firing), records.Mute{Muted: card.Muted{Until: time.Now().Add(time.Hour), By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	if n.drawn(context.Background(), firing) {
		t.Error("drawn: want no render for a held-back notification")
	}
	f.Calls = nil
	sendAll(t, n, firing)
	if len(f.Calls) != 0 {
		t.Errorf("calls while muted: %v", f.Calls)
	}
}

// heldBack is a notifier with a notification held back as a window holds one, and nothing holding it any more (the
// notifier has no windows).
func heldBack(t *testing.T) (*Notifier, *fakeBot, card.Payload) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	alertmanagerOf(n).Seen(p)
	if err := n.messages.Hold(card.GroupKey(p), p); err != nil {
		t.Fatal(err)
	}
	if got := n.messages.HeldGroups(); len(got) != 1 {
		t.Fatalf("held = %v", got)
	}
	return n, f, p
}

func TestAHeldNotificationStaysWhenWhatFiresCantBeRead(t *testing.T) {
	n, f, p := heldBack(t)
	reads := 0
	n.firingNow = func(context.Context, map[string]string) ([]card.Alert, error) {
		reads++
		return nil, errors.New("403 Forbidden")
	}
	n.ReleaseHeld(context.Background())
	if reads == 0 || len(f.Calls) != 0 {
		t.Errorf("reads %d, calls %v; want a read and nothing posted", reads, f.Calls)
	}
	if _, ok := n.messages.AllHeld()[card.GroupKey(p)]; !ok {
		t.Fatal("the held notification was dropped")
	}
	// The next round reads again, and posts once it can
	n.firingNow = alertmanagerOf(n).Read
	n.ReleaseHeld(context.Background())
	if notifytest.Count(f.Calls, notifytest.PostCard) != 1 || len(n.messages.HeldGroups()) != 0 {
		t.Errorf("calls %v, held %v", f.Calls, n.messages.HeldGroups())
	}
}

func TestTwoReleasesPostAGroupOnce(t *testing.T) {
	n, f, _ := heldBack(t)
	read := alertmanagerOf(n).Read
	gate := make(chan struct{})
	n.firingNow = func(ctx context.Context, l map[string]string) ([]card.Alert, error) {
		<-gate // both calls are past their look at what is held
		return read(ctx, l)
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); n.ReleaseHeld(context.Background()) }()
	}
	time.Sleep(50 * time.Millisecond)
	close(gate)
	wg.Wait()
	// And a third, later, with the stale copy a slow round might hold
	n.ReleaseHeld(context.Background())
	if f.Posts != 1 {
		t.Errorf("posts = %d, calls %v", f.Posts, f.Calls)
	}
}

func TestResolveWhileNotificationsAreOffReplacesWhatWasHeld(t *testing.T) {
	n, f, p := heldBack(t)
	// Notifications are switched off (nothing is released while off), then the resolve comes
	n.ops = offOps
	resolved := card.Payload{Alerts: []card.Alert{alert("resolved", "Unhealthy")}}
	if err := n.closeWhileOff(context.Background(), resolved); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.messages.AllHeld()[card.GroupKey(p)]; ok {
		t.Error("the stale firing notification is still held")
	}
	n.ops = nil
	n.ReleaseHeld(context.Background())
	if len(f.Calls) != 0 {
		t.Errorf("calls after switching on: %v", f.Calls)
	}
}

func TestRecordsSurviveARestart(t *testing.T) {
	n, file := testNotifier(t, &fakeBot{})
	p := card.Payload{Alerts: []card.Alert{alert("firing", "Unhealthy")}}
	if err := n.messages.PutWindow(records.Window{Window: maintenance.Window{ID: "w1", Targets: []maintenance.Target{{ModelID: "m"}}, End: time.Now().Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	if err := n.messages.Hold(card.GroupKey(p), p); err != nil {
		t.Fatal(err)
	}
	again := newRecords(file)
	if len(again.AllWindows()) != 1 || len(again.HeldGroups()) != 1 {
		t.Errorf("windows %d, held %d after a reload", len(again.AllWindows()), len(again.HeldGroups()))
	}
	// Windows ended long ago are dropped
	_ = again.PutWindow(records.Window{Window: maintenance.Window{ID: "old", Targets: []maintenance.Target{{ModelID: "m"}}, End: time.Now().Add(-401 * 24 * time.Hour)}})
	if _, ok := again.Window("old"); ok {
		t.Error("a window ended 401 days ago is kept")
	}
}

func TestEndedOrDeletedWindowIsNotWrittenBack(t *testing.T) {
	s := newRecords(t.TempDir())
	win := records.Window{Window: maintenance.Window{ID: "w1", Targets: []maintenance.Target{{ModelID: "m"}}, Start: time.Now().Add(-time.Minute), End: time.Now().Add(time.Hour)}}
	if err := s.PutWindow(win); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.EndWindow(win.ID, "", time.Now()); !ok {
		t.Fatal("not ended")
	}
	// The watcher still has the copy it read before: a phase seen that has changed isn't written
	_ = s.AppliedWindow(win.ID, records.PhaseActive, records.PhaseDone)
	if w, _ := s.Window(win.ID); w.Phase != records.PhaseNone {
		t.Errorf("phase %q written over the one seen", w.Phase)
	}
	if _, ok, _ := s.DeleteWindow(win.ID, "", time.Now()); !ok {
		t.Fatal("not deleted")
	}
	if _, ok := s.Window(win.ID); ok {
		t.Error("a deleted window is still listed")
	}
	if _, ok, _ := s.EndWindow(win.ID, "", time.Now()); ok {
		t.Error("a deleted window ended")
	}
	// Applied to its end (its cards redrawn): forgotten
	_ = s.AppliedWindow(win.ID, records.PhaseNone, records.PhaseDone)
	if len(s.AllWindows()) != 0 {
		t.Error("a deleted window kept after it was applied")
	}
}
