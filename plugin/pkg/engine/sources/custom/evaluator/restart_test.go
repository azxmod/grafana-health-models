package evaluator

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

func TestCanceledStepIsNoResult(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	ctx, cancel := context.WithCancel(context.Background())
	f.ev.query = func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		cancel()
		return nil, context.Canceled
	}
	f.ev.Step(ctx)
	if len(store.changes) != 0 || len(f.ev.pending) != 0 {
		t.Errorf("a canceled step stored %v, pending %v", store.changes, f.ev.pending)
	}
	if _, err := f.ev.States(context.Background(), "shop"); !errors.Is(err, custom.ErrNotReady) {
		t.Errorf("States after a canceled step: %v", err)
	}
}

func TestNotReadyUntilEverySignalRan(t *testing.T) {
	f := newEvalFixture(t, &fakeStore{})
	src := f.ev.src
	src.SetEvaluations(f.ev)
	ctx := context.Background()
	// The alert rule must not see "nothing fired" before the first evaluation: it would resolve open alerts
	if _, err := src.FiredAlerts(ctx, time.Time{}); !errors.Is(err, custom.ErrNotReady) {
		t.Errorf("FiredAlerts before the first evaluation: %v", err)
	}
	// The views show Unknown meanwhile
	if es, err := src.Entities(ctx, "custom/shop"); err != nil || es[1].Properties.HealthState != "Unknown" {
		t.Errorf("Entities before the first evaluation: %v, %v", es, err)
	}
	f.value = 2
	f.step()
	if fired, err := src.FiredAlerts(ctx, time.Time{}); err != nil || len(fired) != 2 {
		t.Errorf("FiredAlerts after: %v, %v", fired, err)
	}
}

// A holder that lost the state and took it back evaluates from what the store has again: another instance may have
// stored changes meanwhile.
func TestResetForgetsTheStatesInMemory(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.value = 2
	f.step()
	if f.state("shop") != "Unhealthy" {
		t.Fatalf("shop = %q", f.state("shop"))
	}
	f.ev.Reset()
	if _, err := f.ev.States(context.Background(), "shop"); !errors.Is(err, custom.ErrNotReady) {
		t.Errorf("States after Reset: %v", err)
	}
	f.step()
	if f.state("shop") != "Unhealthy" || len(store.changes) != 3 {
		t.Errorf("shop = %q, changes = %v; want the states read from the store, no new change", f.state("shop"), store.changes)
	}
}

func TestOldStatesSurviveARestart(t *testing.T) {
	// Unhealthy for 60 days (longer than the retention): still alerting, and not a new change
	store := &fakeStore{}
	at := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []Change{{Entity: "web", Signal: "latency"}, {Entity: "web"}, {Entity: "shop"}} {
		c.Time, c.Model, c.Previous, c.State = at, "shop", "Healthy", "Unhealthy"
		store.changes = append(store.changes, c)
	}
	f := newEvalFixture(t, store)
	f.ev.src.SetEvaluations(f.ev)
	f.value = 2
	f.step()
	if len(store.changes) != 3 {
		t.Errorf("changes = %v", store.changes)
	}
	fired, err := f.ev.src.FiredAlerts(context.Background(), f.now.Add(-30*24*time.Hour))
	if err != nil || len(fired) != 2 || !fired[0].Fired.Equal(at) {
		t.Errorf("FiredAlerts = %v, %v", fired, err)
	}
	start, _, _, _ := f.ev.EntityHistory(context.Background(), "shop", "web", f.now.Add(-time.Hour), f.now)
	if start != "Unhealthy" {
		t.Errorf("the state at the start of the range = %s", start)
	}
}

func TestChangedSignalRunsAtOnceAndRemovedEntitiesGo(t *testing.T) {
	f := newEvalFixture(t, &fakeStore{})
	f.step()
	runs := f.runs
	f.step()
	if f.runs != runs {
		t.Fatal("ran again before its interval")
	}
	// A new threshold (a reload of the file) evaluates the signal now
	m := f.ev.src.Loaded(context.Background())[0]
	for i := range m.Entities {
		if g := m.Entities[i].Properties.SignalGroups.Datasources; g != nil {
			th := 100.0
			g.Signals[0].EvaluationRules.UnhealthyRule = &healthmodels.Rule{Operator: "GreaterThan", Threshold: &th}
		}
	}
	f.ev.models["shop"].entities["gone"] = &evalEntity{}
	f.step()
	if f.runs != runs+1 {
		t.Errorf("runs = %d, want %d: a changed signal runs at once", f.runs, runs+1)
	}
	if _, ok := f.ev.models["shop"].entities["gone"]; ok {
		t.Error("a removed entity stays")
	}
}
