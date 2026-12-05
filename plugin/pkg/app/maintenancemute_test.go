package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest/shop"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
	"github.com/azxmod/grafana-health-models/pkg/features/maintenance"
	"github.com/azxmod/grafana-health-models/pkg/features/mute"
)

// The mutes and the maintenance windows are two features that plug into one notifier; what they do together is
// tested here, where they are wired together.

// mmFixture is a notifier with the mutes and the windows wired as NewApp wires them.
type mmFixture struct {
	n  *notify.Notifier
	w  *maintenance.Windows
	m  *mute.Mutes
	am *notifytest.Alertmanager
	f  *notifytest.FakeBot
}

func newMMFixture(t *testing.T) mmFixture {
	t.Helper()
	x := mmFixture{am: notifytest.NewAlertmanager(), f: &notifytest.FakeBot{}}
	st := state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "state"))))
	x.n = notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: x.f}, State: st, FiringNow: x.am.Read,
		Operations: shop.Ops})
	x.w = maintenance.New(x.n, maintenance.Options{
		Graphs: func(context.Context, string) ([]graph.GraphNode, []graph.GraphEdge, error) {
			return []graph.GraphNode{{ID: "checkout", Title: "Checkout"}}, nil, nil
		},
		Models: func(context.Context) (map[string]string, error) {
			return map[string]string{notifytest.ShopID: "shop"}, nil
		},
	})
	x.m = mute.New(x.n, mute.EditorsAndAdmins)
	x.n.Use(notify.Hooks{Windows: x.w, Rounds: []func(context.Context){x.m.Round, x.w.Round}})
	return x
}

func (x mmFixture) send(t *testing.T, ps ...card.Payload) {
	t.Helper()
	notifytest.Send(t, x.n.HandleNotify, x.am, ps...)
}

func (x mmFixture) held(group string) bool {
	for _, g := range x.n.Records().HeldGroups() {
		if g == group {
			return true
		}
	}
	return false
}

func (x mmFixture) addWindow(t *testing.T) records.Window {
	t.Helper()
	win := records.Window{Created: time.Now(), Window: hmmaint.Window{
		ID:      "w1",
		Targets: []hmmaint.Target{{ModelID: notifytest.ShopID, Model: "shop"}},
		Start:   time.Now().Add(-time.Minute),
		End:     time.Now().Add(time.Hour),
	}}
	if err := x.n.Records().PutWindow(win); err != nil {
		t.Fatal(err)
	}
	return win
}

// endWindow moves the window's end into the past and applies it (the watcher's step).
func (x mmFixture) endWindow(t *testing.T, win records.Window) {
	t.Helper()
	win.End = time.Now().Add(-time.Second)
	if err := x.n.Records().PutWindow(win); err != nil {
		t.Fatal(err)
	}
	x.w.Round(context.Background())
}

func TestMaintenanceOverlapsAMute(t *testing.T) {
	x := newMMFixture(t)
	p := notifytest.On("checkout", "firing", "Unhealthy")
	group := card.GroupKey(p)
	win := x.addWindow(t)
	if err := x.m.Set(context.Background(), group, &records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
		t.Fatal(err)
	}
	x.send(t, p)
	// The mute ends first: the window still holds it
	if err := x.m.Set(context.Background(), group, nil); err != nil {
		t.Fatal(err)
	}
	if len(x.f.Calls) != 0 {
		t.Fatalf("posted while the window holds: %v", x.f.Calls)
	}
	if !x.held(group) {
		t.Fatal("the notification wasn't handed to the window")
	}
	x.endWindow(t, win)
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PostCard {
		t.Errorf("after both: %v", x.f.Calls)
	}
}

func TestAMuteThatOutlastsAWindowHoldsOnlyTheNewestState(t *testing.T) {
	x := newMMFixture(t)
	firing := notifytest.On("checkout", "firing", "Unhealthy")
	group := card.GroupKey(firing)
	win := x.addWindow(t)
	x.send(t, firing) // the window holds it
	if err := x.m.Set(context.Background(), group, &records.Mute{Muted: card.Muted{By: "editor", Until: time.Now().Add(2 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	x.send(t, notifytest.On("checkout", "resolved", "Unhealthy")) // the mute holds the resolve: the window's older firing is gone
	if x.held(group) {
		t.Fatal("an older notification is still held by the window")
	}
	x.endWindow(t, win)
	if err := x.m.Set(context.Background(), group, nil); err != nil {
		t.Fatal(err)
	}
	if len(x.f.Calls) != 0 {
		t.Errorf("a stale firing alert was posted: %v", x.f.Calls)
	}
}
