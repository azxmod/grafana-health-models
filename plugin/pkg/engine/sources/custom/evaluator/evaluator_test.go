package evaluator

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// fakeStore keeps changes in memory.
type fakeStore struct {
	mu      sync.Mutex
	changes []Change
	failing bool
	// unreadable makes every read fail
	unreadable bool
	seen       map[string]time.Time
	entities   map[string][]EntityInfo
}

var _ Store = (*fakeStore)(nil)

func (f *fakeStore) Seen(_ context.Context, model string, at time.Time, es []EntityInfo) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		return errors.New("store down")
	}
	if f.seen == nil {
		f.seen, f.entities = map[string]time.Time{}, map[string][]EntityInfo{}
	}
	f.seen[model], f.entities[model] = at, es
	return nil
}

func (f *fakeStore) Evaluated(_ context.Context, model string) (time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unreadable {
		return time.Time{}, false, errors.New("store unreadable")
	}
	at, ok := f.seen[model]
	return at, ok, nil
}

func (f *fakeStore) Write(_ context.Context, c Change) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		return errors.New("store down")
	}
	f.changes = append(f.changes, c)
	return nil
}

func (f *fakeStore) Last(ctx context.Context, model, entity, signal string, before time.Time) (Change, bool, error) {
	cs, err := f.Changes(ctx, model, entity, signal, time.Time{}, before)
	if err != nil || len(cs) == 0 {
		return Change{}, false, err
	}
	return cs[len(cs)-1], true, nil
}

func (f *fakeStore) Changes(_ context.Context, model, entity, signal string, from, to time.Time) ([]Change, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unreadable {
		return nil, errors.New("store unreadable")
	}
	var out []Change
	for _, c := range f.changes {
		if c.Model == model && c.Entity == entity && c.Signal == signal && !c.Time.Before(from) && !c.Time.After(to) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, nil
}

// evalFixture is a model "shop" (root shop, child web with one signal "latency", Unhealthy above 1, Degraded above
// 0.5) evaluated against a value the test sets.
type evalFixture struct {
	ev    *Evaluator
	store *fakeStore
	now   time.Time
	value float64
	err   error
	runs  int
}

func newEvalFixture(t *testing.T, store *fakeStore) *evalFixture {
	t.Helper()
	return newEvalFixtureOf(t, store, model("shop"))
}

// newEvalFixtureOf is the fixture on the model file given (named shop).
func newEvalFixtureOf(t *testing.T, store *fakeStore, file string) *evalFixture {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "shop.yaml", file)
	src, _ := newSource(dir)
	f := &evalFixture{store: store, now: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)}
	q := func(_ context.Context, ds healthmodels.DatasourceRef, query json.RawMessage, from, to time.Time) ([]float64, error) {
		f.runs++
		if ds.UID != "testdata" || to.Sub(from) < 5*time.Minute {
			t.Errorf("query on %v over %v", ds, to.Sub(from))
		}
		if f.err != nil {
			return nil, f.err
		}
		return []float64{99, f.value}, nil
	}
	f.ev = NewEvaluator(src, q, store)
	f.ev.now = func() time.Time { return f.now }
	return f
}

func (f *evalFixture) step() { f.ev.Step(context.Background()) }

func (f *evalFixture) state(entity string) string {
	st, _ := f.ev.States(context.Background(), "shop")
	return st[entity].State
}

func TestEvaluatorStatesAndChanges(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	// The test model has only an unhealthy rule: edit through the entity's rules isn't possible, so values are 0 or 2
	f.value = 0
	f.step()
	if f.state("web") != "Healthy" || f.state("shop") != "Healthy" {
		t.Fatalf("states = %v", f.state("web"))
	}
	st, _ := f.ev.States(context.Background(), "shop")
	if s := st["web"].Signals["latency"]; s.Value == nil || *s.Value != 0 || s.HealthState != "Healthy" || !s.ReportedAt.Equal(f.now) {
		t.Errorf("signal = %+v", s)
	}
	// First sight: Unknown → Healthy for the signal and both entities
	if len(store.changes) != 3 {
		t.Fatalf("changes = %v", store.changes)
	}

	// Not due yet: no query
	runs := f.runs
	f.now = f.now.Add(30 * time.Second)
	f.value = 2
	f.step()
	if f.runs != runs || f.state("web") != "Healthy" {
		t.Errorf("ran before its interval: runs %d→%d, web %s", runs, f.runs, f.state("web"))
	}

	// Due: Unhealthy, rolled up to the root
	f.now = f.now.Add(31 * time.Second)
	f.step()
	if f.state("web") != "Unhealthy" || f.state("shop") != "Unhealthy" {
		t.Fatalf("web %s, shop %s", f.state("web"), f.state("shop"))
	}
	start, tr, end, err := f.ev.EntityHistory(context.Background(), "shop", "shop", f.now.Add(-time.Hour), f.now)
	if err != nil || start != "Unknown" || end != "Unhealthy" || len(tr) != 2 || tr[0].NewState != "Healthy" || tr[1].PreviousState != "Healthy" || tr[1].Reason != "web" {
		t.Errorf("history = %s %v %s %v", start, tr, end, err)
	}
	_, tr, _, _ = f.ev.EntityHistory(context.Background(), "shop", "web", f.now.Add(-time.Hour), f.now)
	if len(tr) != 2 || tr[1].Reason != "" && tr[1].Reason != "latency" {
		t.Errorf("web history = %v", tr)
	}
	pts, err := f.ev.SignalHistory(context.Background(), "shop", "web", "latency", f.now.Add(-time.Hour), f.now)
	if err != nil || len(pts) < 2 || pts[len(pts)-1].HealthState != "Unhealthy" || *pts[len(pts)-1].Value != 2 {
		t.Errorf("signal history = %v %v", pts, err)
	}
	// The range starts after the first change: the state at its start is the last one before
	start, tr, _, _ = f.ev.EntityHistory(context.Background(), "shop", "web", f.now.Add(-45*time.Second), f.now)
	if start != "Healthy" || len(tr) != 1 {
		t.Errorf("start %s, %v", start, tr)
	}

	// Back to healthy
	f.now = f.now.Add(time.Minute)
	f.value = 0
	f.step()
	if f.state("shop") != "Healthy" {
		t.Errorf("shop = %s", f.state("shop"))
	}
}

func TestEvaluatorErrorsMakeSignalsUnknown(t *testing.T) {
	f := newEvalFixture(t, &fakeStore{})
	f.err = errors.New("datasource not found")
	f.step()
	st, _ := f.ev.States(context.Background(), "shop")
	s := st["web"].Signals["latency"]
	if s.HealthState != "Unknown" || s.Value != nil || s.Error != "datasource not found" || st["shop"].State != "Unknown" {
		t.Errorf("status = %+v, shop %s", s, st["shop"].State)
	}
}

func TestEvaluatorContinuesFromTheStore(t *testing.T) {
	// A restart: the store knows web and shop were Unhealthy since 11:00, so an Unhealthy result is no change
	store := &fakeStore{}
	at := time.Date(2026, 10, 1, 11, 0, 0, 0, time.UTC)
	for _, c := range []Change{{Entity: "web", Signal: "latency"}, {Entity: "web"}, {Entity: "shop"}} {
		c.Time, c.Model, c.Previous, c.State = at, "shop", "Healthy", "Unhealthy"
		store.changes = append(store.changes, c)
	}
	f := newEvalFixture(t, store)
	f.value = 2
	f.step()
	if len(store.changes) != 3 {
		t.Errorf("changes = %v", store.changes)
	}
	st, _ := f.ev.States(context.Background(), "shop")
	if !st["shop"].Changed.Equal(at) || st["shop"].State != "Unhealthy" {
		t.Errorf("shop = %+v", st["shop"])
	}
}

func TestEvaluatorRetriesStoring(t *testing.T) {
	store := &fakeStore{failing: true}
	f := newEvalFixture(t, store)
	f.step()
	if len(store.changes) != 0 || len(f.ev.pending) != 3 {
		t.Fatalf("changes %v, pending %v", store.changes, f.ev.pending)
	}
	store.failing = false
	f.step()
	if len(store.changes) != 3 || len(f.ev.pending) != 0 {
		t.Errorf("changes %v, pending %v", store.changes, f.ev.pending)
	}
}

func TestReduce(t *testing.T) {
	nan := func() float64 { var z float64; return z / z }()
	vals := []float64{4, nan, 1, 7}
	for reducer, want := range map[string]float64{"": 7, "last": 7, "mean": 4, "min": 1, "max": 7, "sum": 12} {
		if got, ok := Reduce(reducer, vals); !ok || got != want {
			t.Errorf("Reduce(%q) = %v, %v; want %v", reducer, got, ok, want)
		}
	}
	if _, ok := Reduce("last", []float64{nan}); ok {
		t.Error("only NaN should have no value")
	}
	if _, ok := Reduce("last", nil); ok {
		t.Error("no values should have no value")
	}
}

func TestSourceServesEvaluatedStatesAndAlerts(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	src := f.ev.src
	src.SetEvaluations(f.ev)
	ctx := context.Background()
	f.value = 2
	f.step()

	entities, err := src.Entities(ctx, "custom/shop")
	if err != nil || entities[0].Properties.HealthState != "Unhealthy" {
		t.Fatalf("Entities = %v, %v", entities, err)
	}
	web, _ := src.Entity(ctx, "custom/shop", "web")
	sig := web.Properties.SignalGroups.FindSignal("latency")
	if web.Properties.HealthState != "Unhealthy" || sig.Status.Value == nil || *sig.Status.Value != 2 {
		t.Errorf("web = %+v", sig.Status)
	}
	// The loaded definition stays Unknown
	if again := src.Loaded(context.Background())[0].Entities[1]; again.Properties.HealthState != "Unknown" || again.Properties.SignalGroups.FindSignal("latency").Status.Value != nil {
		t.Error("the loaded model was changed")
	}

	fired, err := src.FiredAlerts(ctx, f.now.Add(-time.Hour))
	if err != nil || len(fired) != 2 {
		t.Fatalf("FiredAlerts = %v, %v", fired, err)
	}
	// The severity is each entity's own setting
	for _, x := range fired {
		if want := map[string]string{"shop": "Sev0", "web": "Sev1"}[x.EntityName]; x.Severity != want {
			t.Errorf("%s alert severity = %s, want %s", x.EntityName, x.Severity, want)
		}
	}
	a := fired[0]
	if a.Condition != "Fired" || a.ModelID != "custom/shop" || !a.NoSourceLinks || a.State != "" || !src.Owns(a.ID) ||
		a.SourceCreatedID == "" {
		t.Errorf("alert = %+v", a)
	}
	var web2 healthmodels.Alert
	for _, x := range fired {
		if x.EntityName == "web" {
			web2 = x
		}
	}
	// The signals' names, not their values: the description is a label of the Grafana alert, and a value that changes
	// with every reading would be another alert each time
	if web2.Description != "latency" {
		t.Errorf("description = %q; want the name of the signal in that state", web2.Description)
	}

	// It recovers: nothing is fired, the alert is in the model's list as resolved
	f.now = f.now.Add(2 * time.Minute)
	f.value = 0
	f.step()
	if fired, _ := src.FiredAlerts(ctx, f.now.Add(-time.Hour)); len(fired) != 0 {
		t.Errorf("FiredAlerts after recovery = %v", fired)
	}
	list, err := src.Alerts(ctx, "custom/shop", "web", f.now.Add(-time.Hour), f.now)
	if err != nil || len(list) != 1 || list[0].Condition != "Resolved" || list[0].Resolved == nil {
		t.Errorf("Alerts = %v, %v", list, err)
	}
	// History through the source
	start, tr, end, err := src.EntityHistory(ctx, "custom/shop", "web", f.now.Add(-time.Hour), f.now)
	if err != nil || start != "Unknown" || end != "Healthy" || len(tr) != 2 {
		t.Errorf("EntityHistory = %s %v %s %v", start, tr, end, err)
	}
}

// runsAfter is how many queries ran in steps taken every 10 seconds for d.
func (f *evalFixture) runsAfter(d time.Duration) int {
	f.runs = 0
	for end := f.now.Add(d); f.now.Before(end); {
		f.now = f.now.Add(10 * time.Second)
		f.step()
	}
	return f.runs
}

func TestDefaultIntervalAppliesToSignalsWithoutTheirOwn(t *testing.T) {
	f := newEvalFixture(t, &fakeStore{})
	f.ev.SetDefaultInterval(2 * time.Minute)
	f.step() // the first run is at once
	if got := f.runsAfter(10 * time.Minute); got != 5 {
		t.Errorf("runs in 10 minutes at 2m = %d, want 5", got)
	}
	// Without the setting: every minute
	g := newEvalFixture(t, &fakeStore{})
	g.step()
	if got := g.runsAfter(10 * time.Minute); got != 10 {
		t.Errorf("runs in 10 minutes at the default = %d, want 10", got)
	}
}

func TestDefaultIntervalChangeTakesEffectAndKeepsTheStates(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.value = 2
	f.step()
	if f.state("web") != "Unhealthy" {
		t.Fatalf("web = %s", f.state("web"))
	}
	changes := len(store.changes)
	f.ev.SetDefaultInterval(5 * time.Minute)
	if got := f.runsAfter(20 * time.Minute); got < 4 || got > 5 {
		t.Errorf("runs in 20 minutes at 5m = %d, want 4 or 5", got)
	}
	if f.state("web") != "Unhealthy" || len(store.changes) != changes {
		t.Errorf("state %s, %d changes (was %d): a changed interval must not change states", f.state("web"), len(store.changes), changes)
	}
	// Values out of range are ignored
	f.ev.SetDefaultInterval(time.Second)
	f.ev.SetDefaultInterval(2 * time.Hour)
	if f.ev.every != 5*time.Minute {
		t.Errorf("every = %v", f.ev.every)
	}
}

func TestASignalsOwnIntervalWinsOverTheDefault(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shop.yaml", strings.Replace(model("shop"), "        query:", "        refreshInterval: PT30S\n        query:", 1))
	src, _ := newSource(dir)
	f := &evalFixture{store: &fakeStore{}, now: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)}
	f.ev = NewEvaluator(src, func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		f.runs++
		return []float64{0}, nil
	}, f.store)
	f.ev.now = func() time.Time { return f.now }
	f.ev.SetDefaultInterval(10 * time.Minute)
	f.step()
	if got := f.runsAfter(5 * time.Minute); got != 10 {
		t.Errorf("runs in 5 minutes with PT30S = %d, want 10", got)
	}
}

func TestMaxIntervalCapsOwnAndDefaultIntervals(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shop.yaml", strings.Replace(model("shop"), "        query:", "        refreshInterval: PT5M\n        query:", 1))
	src, _ := newSource(dir)
	f := &evalFixture{store: &fakeStore{}, now: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)}
	f.ev = NewEvaluator(src, func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		f.runs++
		return []float64{0}, nil
	}, f.store)
	f.ev.now = func() time.Time { return f.now }
	f.ev.SetMaxInterval(time.Minute)
	f.step()
	if got := f.runsAfter(5 * time.Minute); got != 5 {
		t.Errorf("runs in 5 minutes with PT5M capped at 1m = %d, want 5", got)
	}
	// Below the shortest interval: the shortest
	f.ev.SetMaxInterval(time.Second)
	if f.ev.max != format.MinInterval {
		t.Errorf("max = %v, want %v", f.ev.max, format.MinInterval)
	}
}

// An entity with an alert for Unhealthy only: moving Degraded, Unhealthy, Degraded is one alert in the history, raised at
// the Unhealthy and resolved at the move back; the Degraded stretches raise nothing, and nothing is fired once it's back.
func TestAlertsHistoryOfAnEntityWithAnUnhealthyAlertOnly(t *testing.T) {
	file := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: shop\nentities:\n  - name: shop\n  - name: web\n" +
		"    alerts: { unhealthy: { severity: Sev2 } }\n    signals:\n      - name: latency\n        datasource: { uid: testdata }\n        query: { scenarioId: random_walk }\n" +
		"        evaluationRules: { degradedRule: { operator: GreaterThan, threshold: 1 }, unhealthyRule: { operator: GreaterThan, threshold: 5 } }\n" +
		"relationships:\n  - { parent: shop, child: web }\n"
	f := newEvalFixtureOf(t, &fakeStore{}, file)
	src := f.ev.src
	src.SetEvaluations(f.ev)
	ctx := context.Background()
	for _, v := range []float64{2, 7, 2} {
		f.now = f.now.Add(2 * time.Minute)
		f.value = v
		f.step()
		fired, err := src.FiredAlerts(ctx, f.now.Add(-time.Hour))
		if want := map[float64]int{2: 0, 7: 1}[v]; err != nil || len(fired) != want {
			t.Fatalf("value %v: FiredAlerts = %v, %v; want %d", v, fired, err, want)
		}
		if v == 7 && fired[0].Severity != "Sev2" {
			t.Errorf("severity = %s, want the entity's Sev2", fired[0].Severity)
		}
	}
	list, err := src.Alerts(ctx, "custom/shop", "web", f.now.Add(-time.Hour), f.now)
	if err != nil || len(list) != 1 || list[0].Condition != "Resolved" || list[0].Resolved == nil || list[0].Name != "web is unhealthy" {
		t.Errorf("Alerts = %v, %v; want one alert, on Unhealthy, resolved at the move back", list, err)
	}
}
