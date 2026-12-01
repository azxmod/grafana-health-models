package maintenance

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	hmmaint "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest/shop"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

const shopID = notifytest.ShopID

// shopGraph: web has checkout and search; checkout has payments.
func shopGraph(context.Context, string) ([]graph.GraphNode, []graph.GraphEdge, error) {
	return []graph.GraphNode{{ID: "web", Title: "Web"}, {ID: "checkout", Title: "Checkout"}, {ID: "payments", Title: "Payments"}, {ID: "search", Title: "Search"}},
		[]graph.GraphEdge{{Source: "web", Target: "checkout"}, {Source: "web", Target: "search"}, {Source: "checkout", Target: "payments"}}, nil
}

func shopNames(context.Context) (map[string]string, error) {
	return map[string]string{shopID: "shop"}, nil
}

// owns says which models a Viewer may maintain (Options.May, the teams that own the model); "owner" owns the shop. editor and
// lead are Editor and Admin in the tests: they need no ownership.
var owns = map[string][]string{"owner": {shopID}}

func mayOwn(_ context.Context, u *backend.User, modelID, _ string) bool {
	return slices.Contains(owns[u.Login], modelID)
}

var on = notifytest.On

// fixture is a notifier with the windows wired as pkg/app wires them.
type fixture struct {
	n  *notify.Notifier
	w  *Windows
	am *notifytest.Alertmanager
	f  *notifytest.FakeBot
}

// options are what a fixture differs in.
type options struct {
	st       *state.Store
	grafana  *grafana.Client
	enriched bool
	// may is Options.May
	may func(ctx context.Context, u *backend.User, modelID, entity string) bool
}

func setup(t *testing.T, o options) fixture {
	if o.st == nil {
		o.st = state.OpenUnlocked(state.Use(statetest.At(filepath.Join(t.TempDir(), "state"))))
	}
	x := fixture{am: notifytest.NewAlertmanager(), f: &notifytest.FakeBot{}}
	ops := shop.Ops
	if o.enriched {
		// A team with a contact point and no channel
		ops = func() notify.Operations {
			return notify.Operations{Notifications: true, Teams: []notify.Team{{ID: "7", Targets: map[string]string{card.KindEnriched: "Mail"}}}}
		}
	}
	x.n = notify.New(notify.Options{Channels: map[string]card.Poster{card.KindTeams: x.f}, State: o.st, FiringNow: x.am.Read,
		Operations: ops})
	if o.may == nil {
		o.may = mayOwn
	}
	x.w = New(x.n, Options{Grafana: o.grafana, Graphs: shopGraph, Models: shopNames, May: o.may})
	x.n.Use(notify.Hooks{Windows: x.w, Rounds: []func(context.Context){x.w.Round}})
	return x
}

func newFixture(t *testing.T) fixture { return setup(t, options{}) }

func (x fixture) send(t *testing.T, ps ...card.Payload) {
	t.Helper()
	notifytest.Send(t, x.n.HandleNotify, x.am, ps...)
}

func (x fixture) held(group string) bool {
	for _, g := range x.n.Records().HeldGroups() {
		if g == group {
			return true
		}
	}
	return false
}

func addWindow(t *testing.T, x fixture, w hmmaint.Window) records.Window {
	t.Helper()
	win := records.Window{Window: w, Created: time.Now()}
	if win.ID == "" {
		win.ID = "w1"
	}
	if len(win.Targets) == 0 {
		win.Targets = entities()
	}
	if win.Start.IsZero() {
		win.Start = time.Now().Add(-time.Minute)
	}
	if err := x.n.Records().PutWindow(win); err != nil {
		t.Fatal(err)
	}
	return win
}

// endWindow moves the window's end into the past and applies it (the watcher's step).
func endWindow(t *testing.T, x fixture, win records.Window) {
	t.Helper()
	win.End = in(-time.Second)
	if err := x.n.Records().PutWindow(win); err != nil {
		t.Fatal(err)
	}
	x.w.Round(context.Background())
}

// entities is the shop as a target: the listed entities, or the Model without any.
func entities(names ...string) []hmmaint.Target {
	t := hmmaint.Target{ModelID: shopID, Model: "shop"}
	for _, n := range names {
		t.Entities = append(t.Entities, hmmaint.TargetEntity{Name: n})
	}
	return []hmmaint.Target{t}
}

func in(d time.Duration) time.Time { return time.Now().Add(d) }

func TestMaintenanceHoldsBackAndPostsWhenItEnds(t *testing.T) {
	x := newFixture(t)
	win := addWindow(t, x, hmmaint.Window{Targets: entities("checkout"), End: in(time.Hour), Reason: "DB upgrade"})
	p := on("payments", "firing", "Unhealthy")
	x.send(t, p)
	if len(x.f.Calls) != 0 {
		t.Fatalf("calls during the window: %v", x.f.Calls)
	}
	if !x.held(card.GroupKey(p)) {
		t.Fatal("the notification isn't held")
	}
	// Another entity is not held
	x.send(t, on("search", "firing", "Degraded"))
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PostCard {
		t.Errorf("search: %v", x.f.Calls)
	}
	// The window ends: still firing, so the card posts (the model's open cards are redrawn too, search's)
	x.f.Calls = nil
	endWindow(t, x, win)
	if notifytest.Count(x.f.Calls, notifytest.PostCard) != 1 {
		t.Errorf("after the window: %v, want the held card posted", x.f.Calls)
	}
	if len(x.n.Records().HeldGroups()) != 0 {
		t.Error("held not cleared")
	}
	if w, _ := x.n.Records().Window(win.ID); w.Phase != records.PhaseDone {
		t.Errorf("phase %q", w.Phase)
	}
}

func TestMaintenanceDoesNotPostWhatRecoveredMeanwhile(t *testing.T) {
	x := newFixture(t)
	win := addWindow(t, x, hmmaint.Window{End: in(time.Hour)})
	x.send(t, on("checkout", "firing", "Unhealthy"), on("checkout", "resolved", "Unhealthy"))
	endWindow(t, x, win)
	if len(x.f.Calls) != 0 {
		t.Errorf("calls: %v; a resolved notification isn't posted", x.f.Calls)
	}
}

func TestMaintenanceUpdatesTheOpenCardWithoutReplies(t *testing.T) {
	x := newFixture(t)
	x.send(t, on("checkout", "firing", "Degraded"))
	win := addWindow(t, x, hmmaint.Window{Name: "Database upgrade", Reason: "DB upgrade", End: in(time.Hour)})
	x.w.changed(context.Background(), win) // the watcher does this when the window begins
	if s := notifytest.LastUpdate(t, x.f); !strings.Contains(s, `"text":"Maintenance Database upgrade: DB upgrade, until {{DATE(2`) || !strings.Contains(s, "DB upgrade") {
		t.Errorf("card in maintenance:\n%s", s)
	}
	x.f.Calls = nil
	x.send(t, on("checkout", "firing", "Unhealthy"))
	if len(x.f.Calls) != 1 || x.f.Calls[0] != notifytest.PutCard1 {
		t.Errorf("calls: %v; want the update and no thread reply", x.f.Calls)
	}
	if s := notifytest.LastUpdate(t, x.f); strings.Contains(s, "Unmute") {
		t.Errorf("a window is not a mute:\n%s", s)
	}
}

func TestADeletedWindowIsForgottenOnceApplied(t *testing.T) {
	x := newFixture(t)
	win := addWindow(t, x, hmmaint.Window{End: in(time.Hour)})
	if _, ok, _ := x.n.Records().DeleteWindow(win.ID, "", time.Now()); !ok {
		t.Fatal("not deleted")
	}
	x.w.Round(context.Background())
	if len(x.n.Records().AllWindows()) != 0 {
		t.Error("a deleted window kept after it was applied")
	}
}

// The plugin may stop at any moment: a window that ended while it was stopped is released by the next instance.
func TestAWindowThatEndedWhileStoppedIsReleasedOnStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	before := state.Open(state.Use(statetest.At(file)))
	statetest.Holding(t, before)
	x := setup(t, options{st: before})
	win := addWindow(t, x, hmmaint.Window{Targets: entities("checkout"), End: in(time.Hour)})
	p := on("checkout", "firing", "Unhealthy")
	x.send(t, p) // held by the window
	x.w.Round(context.Background())
	if w, _ := x.n.Records().Window(win.ID); w.Phase != records.PhaseActive {
		t.Fatalf("phase %q", w.Phase)
	}
	// The window ends while the plugin is stopped (here: its end moved into the past before the stop)
	win.End, win.Phase = in(-time.Minute), records.PhaseActive
	_ = x.n.Records().PutWindow(win)
	before.Release()

	after := state.Open(state.Use(statetest.At(file)))
	y := setup(t, options{st: after})
	y.am.Seen(p) // it still fires
	statetest.Holding(t, after)
	y.w.Round(context.Background()) // the watcher's first round
	if notifytest.Count(y.f.Calls, notifytest.PostCard) != 1 {
		t.Errorf("calls = %v; want the held card posted", y.f.Calls)
	}
	if w, _ := y.n.Records().Window(win.ID); w.Phase != records.PhaseDone || len(y.n.Records().HeldGroups()) != 0 {
		t.Errorf("phase %q, held %v", w.Phase, y.n.Records().HeldGroups())
	}
	// Once: the next round posts nothing
	y.f.Calls = nil
	y.w.Round(context.Background())
	if len(y.f.Calls) != 0 {
		t.Errorf("second round: %v", y.f.Calls)
	}
	after.Release()
}
