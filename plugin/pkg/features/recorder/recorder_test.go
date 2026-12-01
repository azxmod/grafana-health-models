package recorder

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
)

var t0 = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

// fakeSource is a model "shop" with a root and a commitment "web" with one signal, and the history Azure would give.
type fakeSource struct {
	entities    []Entity
	transitions map[string][]db.Transition // by entity, all of its history
	points      []Point
	fail        error
	// historyFail fails the history reads only (the listing works)
	historyFail error
	entityReads []time.Time // the from of each entity history read
	signalReads int
	listings    int
	// snapshot is what the source keeps of each read (nil: none); models are the IDs it lists
	snapshot []byte
	models   []string
	// incomplete: a datasource didn't answer the model list
	incomplete bool
}

func (f *fakeSource) Models(context.Context) (ModelList, error) {
	ids := f.models
	if ids == nil {
		ids = []string{"shop"}
	}
	l := ModelList{IDs: ids, Complete: !f.incomplete}
	if f.snapshot != nil {
		l.Snapshots = map[string][]byte{"ds": f.snapshot}
	}
	return l, nil
}

func (f *fakeSource) Entities(context.Context, string) (Listing, error) {
	f.listings++
	if f.fail != nil {
		return Listing{}, f.fail
	}
	return Listing{Entities: f.entities, Snapshot: f.snapshot}, nil
}

func (f *fakeSource) EntityHistory(_ context.Context, _, entity string, from, to time.Time) (History, error) {
	f.entityReads = append(f.entityReads, from)
	if f.fail != nil {
		return History{}, f.fail
	}
	if f.historyFail != nil {
		return History{}, f.historyFail
	}
	h := History{Start: "Healthy"}
	for _, t := range f.transitions[entity] {
		switch {
		case t.At.Before(from):
			h.Start = t.New
		case !t.At.After(to):
			h.Transitions = append(h.Transitions, t)
		}
	}
	return h, nil
}

func (f *fakeSource) SignalHistory(_ context.Context, _, _, _ string, from, to time.Time) ([]Point, error) {
	f.signalReads++
	var out []Point
	for _, p := range f.points {
		if !p.At.Before(from) && !p.At.After(to) {
			out = append(out, p)
		}
	}
	return out, nil
}

type fixture struct {
	src *fakeSource
	d   *db.DB
	rec *Recorder
	now time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := dbtest.DB(t)
	v := 3.0
	f := &fixture{now: t0, d: d, src: &fakeSource{
		entities: []Entity{
			{ID: "shop", DisplayName: "Shop", State: "Healthy"},
			{ID: "web", DisplayName: "Web", State: "Healthy", Parent: "shop", Commitment: true, Signals: []Signal{{Name: "latency", State: "Healthy", Value: &v}}},
		},
		transitions: map[string][]db.Transition{
			"web": {
				{At: t0.Add(-48 * time.Hour), Previous: "Healthy", New: "Degraded", Reason: "Latency"},
				{At: t0.Add(-47 * time.Hour), Previous: "Degraded", New: "Healthy"},
			},
		},
		points: []Point{{At: t0.Add(-3 * time.Hour), State: "Healthy", Value: &v}, {At: t0.Add(-2 * time.Hour), State: "Healthy"},
			{At: t0.Add(-time.Hour), State: "Degraded"}, {At: t0.Add(-30 * time.Minute), State: "Healthy"}},
	}}
	f.rec = New(f.src, d, func() time.Duration { return 400 * 24 * time.Hour })
	f.rec.now = func() time.Time { return f.now }
	return f
}

func (f *fixture) round(t *testing.T) {
	t.Helper()
	f.rec.Round(context.Background())
}

func (f *fixture) history(t *testing.T, entity string) []db.Transition {
	t.Helper()
	ts, err := f.d.Transitions(context.Background(), "shop", entity, f.now.Add(-60*24*time.Hour), f.now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func TestFirstSightCopiesThirtyDays(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	ents, _ := f.d.Entities(context.Background(), "shop")
	web := ents["web"]
	if web.DisplayName != "Web" || web.Parent != "shop" || !web.LastSeen.Equal(t0) || web.FirstSeen.After(t0.Add(-29*24*time.Hour)) {
		t.Fatalf("entity = %+v", web)
	}
	got := f.history(t, "web")
	// a baseline at the copy's start, then Azure's two transitions
	if len(got) != 3 || got[0].New != "Healthy" || !got[0].At.Equal(web.FirstSeen) || got[1].New != "Degraded" || got[1].Reason != "Latency" || got[2].New != "Healthy" {
		t.Fatalf("web history = %+v", got)
	}
	// the root had no transitions: it still has the state it held
	if root := f.history(t, "shop"); len(root) != 1 || root[0].New != "Healthy" {
		t.Fatalf("root history = %+v", root)
	}
	// signal changes only, with the value at the change
	ps, _ := f.d.SignalPoints(context.Background(), "shop", "web", "latency", t0.Add(-24*time.Hour), t0)
	if len(ps) != 3 || ps[0].State != "Healthy" || ps[0].Value == nil || *ps[0].Value != 3 || ps[1].State != "Degraded" || ps[2].State != "Healthy" {
		t.Fatalf("signal points = %+v", ps)
	}
}

func TestQuietRoundsReadNothingMoreAndRepeatsStoreNothing(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	reads, sig := len(f.src.entityReads), f.src.signalReads
	for i := 1; i <= 5; i++ {
		f.now = t0.Add(time.Duration(i) * time.Minute)
		f.round(t)
	}
	if len(f.src.entityReads) != reads || f.src.signalReads != sig {
		t.Errorf("history reads after quiet rounds: %d entity, %d signal", len(f.src.entityReads)-reads, f.src.signalReads-sig)
	}
	if f.src.listings != 6 {
		t.Errorf("listings = %d", f.src.listings)
	}
	ents, _ := f.d.Entities(context.Background(), "shop")
	if !ents["web"].LastSeen.Equal(f.now) {
		t.Errorf("last seen = %v", ents["web"].LastSeen)
	}
	// the same read again (a second instance, a retry) stores nothing new
	before := len(f.history(t, "web"))
	f.rec.Reset()
	f.rec.Reconcile = time.Nanosecond
	f.round(t)
	if n := len(f.history(t, "web")); n != before {
		t.Errorf("history grew from %d to %d", before, n)
	}
}

func TestAChangeIsReadWhenTheStateDiffers(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	f.now = t0.Add(time.Minute)
	changedAt := t0.Add(30 * time.Second)
	f.src.transitions["web"] = append(f.src.transitions["web"], db.Transition{At: changedAt, Previous: "Healthy", New: "Unhealthy", Reason: "Errors"})
	f.src.entities[1].State = "Unhealthy"
	reads := len(f.src.entityReads)
	f.round(t)
	if len(f.src.entityReads) != reads+1 {
		t.Fatalf("entity reads = %d", len(f.src.entityReads)-reads)
	}
	last, ok, _ := f.d.LastTransition(context.Background(), "shop", "web", f.now)
	if !ok || last.New != "Unhealthy" || !last.At.Equal(changedAt) {
		t.Fatalf("last = %+v", last)
	}
	// the root's state didn't differ: not read
	if len(f.src.entityReads) != reads+1 {
		t.Error("an entity in its recorded state was read")
	}
}

func TestAStopIsFilledFromLastSeen(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	// the recorder is gone for two days; the entity went Unhealthy and Healthy again meanwhile
	f.src.transitions["web"] = append(f.src.transitions["web"],
		db.Transition{At: t0.Add(10 * time.Hour), Previous: "Healthy", New: "Unhealthy"},
		db.Transition{At: t0.Add(11 * time.Hour), Previous: "Unhealthy", New: "Healthy"})
	f.rec = New(f.src, f.d, nil) // a new process: nothing in memory
	f.now = t0.Add(48 * time.Hour)
	f.rec.now = func() time.Time { return f.now }
	f.src.entityReads = nil
	f.round(t)
	if len(f.src.entityReads) != 2 {
		t.Fatalf("both entities are read after a stop, from where they were last seen: %v", f.src.entityReads)
	}
	for _, from := range f.src.entityReads {
		if want := t0.Add(-overlap); !from.Equal(want) {
			t.Errorf("read from %v, want %v", from, want)
		}
	}
	got := f.history(t, "web")
	if len(got) != 5 || got[3].New != "Unhealthy" || got[4].New != "Healthy" {
		t.Fatalf("web history = %+v", got)
	}
}

func TestAStopLongerThanTheDepthIsCapped(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	f.rec = New(f.src, f.d, nil)
	f.now = t0.Add(90 * 24 * time.Hour)
	f.rec.now = func() time.Time { return f.now }
	f.src.entityReads = nil
	f.round(t)
	for _, from := range f.src.entityReads {
		if want := f.now.Add(-f.rec.Depth); !from.Equal(want) {
			t.Errorf("read from %v, want %v", from, want)
		}
	}
}

func TestFailureBacksOffAndKeepsTheEntityForNextTime(t *testing.T) {
	f := newFixture(t)
	f.src.historyFail = errors.New("429")
	f.round(t)
	if ents, _ := f.d.Entities(context.Background(), "shop"); len(ents) != 0 {
		t.Fatalf("an entity that could not be read was marked seen: %+v", ents)
	}
	reads := len(f.src.entityReads)
	f.now = t0.Add(30 * time.Second) // within the back-off (two minutes)
	f.round(t)
	if len(f.src.entityReads) != reads {
		t.Error("copied again before the back-off ended")
	}
	f.src.historyFail = nil
	f.now = t0.Add(3 * time.Minute)
	f.round(t)
	if ents, _ := f.d.Entities(context.Background(), "shop"); len(ents) != 2 {
		t.Fatalf("entities = %+v", ents)
	}
	if got := f.history(t, "web"); len(got) != 3 {
		t.Fatalf("history = %+v", got)
	}
}

func TestFailingNamesTheModelsThatFailAndForgetsThemWhenTheyRecover(t *testing.T) {
	f := newFixture(t)
	f.src.fail = errors.New("429")
	f.round(t)
	f.now = t0.Add(3 * time.Minute)
	f.round(t)
	got := f.rec.Failing()["shop"]
	if got.Rounds != 2 || got.Error != "429" || !got.Since.Equal(t0) || !got.At.Equal(t0.Add(3*time.Minute)) {
		t.Fatalf("failing = %+v", f.rec.Failing())
	}
	f.src.fail = nil
	f.now = t0.Add(10 * time.Minute)
	f.round(t)
	if len(f.rec.Failing()) != 0 {
		t.Errorf("a recovered model is still failing: %+v", f.rec.Failing())
	}
}

func TestSignalChangesAreReadWhenTheirStateDiffers(t *testing.T) {
	f := newFixture(t)
	f.round(t)
	sig := f.src.signalReads
	f.now = t0.Add(time.Minute)
	f.src.points = append(f.src.points, Point{At: t0.Add(30 * time.Second), State: "Unhealthy"})
	f.src.entities[1].Signals[0].State = "Unhealthy"
	f.round(t)
	if f.src.signalReads != sig+1 {
		t.Fatalf("signal reads = %d", f.src.signalReads-sig)
	}
	p, ok, _ := f.d.LastSignalPoint(context.Background(), "shop", "web", "latency", f.now)
	if !ok || p.State != "Unhealthy" {
		t.Fatalf("last point = %+v", p)
	}
}

func TestPruneRunsHourlyWithTheRetention(t *testing.T) {
	f := newFixture(t)
	f.rec.Retention = func() time.Duration { return 2 * 24 * time.Hour }
	f.round(t) // transitions at -48 h and -47 h exist; the cut is at -48 h
	f.now = t0.Add(5 * 24 * time.Hour)
	f.round(t)
	ts, _ := f.d.Transitions(context.Background(), "shop", "web", t0.Add(-60*24*time.Hour), f.now.Add(time.Hour))
	// only the last row before the cut stays: the state the retained window starts in
	if len(ts) != 1 || ts[0].New != "Healthy" {
		t.Fatalf("old rows stay: %+v", ts)
	}
}
