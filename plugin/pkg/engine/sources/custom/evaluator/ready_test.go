package evaluator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

func TestStoreReadFailureLeavesTheModelNotReady(t *testing.T) {
	// A store that can't be read must not look like "nothing stored": that would record Unknown → X at now and raise
	// a new alert for an entity that has been unhealthy for a while
	store := &fakeStore{}
	at := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []Change{{Entity: "web", Signal: "latency"}, {Entity: "web"}, {Entity: "shop"}} {
		c.Time, c.Model, c.Previous, c.State = at, "shop", "Healthy", "Unhealthy"
		store.changes = append(store.changes, c)
	}
	f := newEvalFixture(t, store)
	f.ev.src.SetEvaluations(f.ev)
	f.value = 2
	store.unreadable = true
	f.step()
	// A store that fails is an error, not a model that is about to be ready: waiting does not help
	if _, err := f.ev.States(context.Background(), "shop"); err == nil || errors.Is(err, custom.ErrNotReady) || !strings.Contains(err.Error(), "can't be read") || len(f.ev.pending) != 0 || len(store.changes) != 3 {
		t.Fatalf("States: %v, pending %v, changes %v", err, f.ev.pending, store.changes)
	}
	if _, err := f.ev.src.FiredAlerts(context.Background(), time.Time{}); err == nil || errors.Is(err, custom.ErrNotReady) {
		t.Errorf("FiredAlerts: %v; want the store's error", err)
	}
	store.unreadable = false
	f.step()
	fired, err := f.ev.src.FiredAlerts(context.Background(), time.Time{})
	if err != nil || len(fired) != 2 || !fired[0].Fired.Equal(at) || len(store.changes) != 3 {
		t.Errorf("after the store is back: %v, %v, changes %v", fired, err, store.changes)
	}
}

func TestReadyOnlyAfterEveryEntityIsLoaded(t *testing.T) {
	// The first read of the store fails for the second entity: the model must not be served from what was loaded
	// before it
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.step()
	em := f.ev.models["shop"]
	if !em.ready {
		t.Fatal("not ready after a step")
	}
	// A new entity appears (a reload): not ready until it is loaded
	em.entities["web"].loaded = false
	store.unreadable = true
	f.now = f.now.Add(time.Minute)
	f.step()
	if _, err := f.ev.States(context.Background(), "shop"); err == nil || errors.Is(err, custom.ErrNotReady) {
		t.Errorf("States with an entity not loaded: %v", err)
	}
	store.unreadable = false
	f.step()
	if _, err := f.ev.States(context.Background(), "shop"); err != nil {
		t.Errorf("States after: %v", err)
	}
}

func TestChangesOfAStepShareItsTime(t *testing.T) {
	store := &fakeStore{}
	f := newEvalFixture(t, store)
	f.value = 2
	f.step()
	for _, c := range store.changes {
		if !c.Time.Equal(f.now) {
			t.Errorf("change %v at %v, want the step's %v", c, c.Time, f.now)
		}
	}
}

func TestIgnoreUnknownDefaultsToTrue(t *testing.T) {
	// One child Healthy and one whose query fails: the Unknown child is left out, so MaxNotHealthy counts one
	dep := &healthmodels.DependenciesRule{AggregationType: "MaxNotHealthy", Unit: "Absolute", UnhealthyThreshold: new(1.0)}
	kids := []states.Child{{State: "Healthy"}, {State: "Unknown"}}
	if got := states.EntityState(nil, kids, dep); got != "Healthy" {
		t.Errorf("state = %s", got)
	}
}

// A model the evaluator does not have at all (the datasource's custom_models_dir is not the app's) is a
// configuration error, not "not evaluated yet"; one it has but has not evaluated is not ready.
func TestModelUnknownToTheEvaluatorIsAnError(t *testing.T) {
	f := newEvalFixture(t, &fakeStore{})
	_, err := f.ev.States(context.Background(), "other")
	if err == nil || errors.Is(err, custom.ErrNotReady) || !strings.Contains(err.Error(), "custom_models_dir") {
		t.Errorf("States of a model the app does not load: %v", err)
	}
	if _, err := f.ev.States(context.Background(), "shop"); !errors.Is(err, custom.ErrNotReady) {
		t.Errorf("States of a loaded model before its first step: %v", err)
	}
}
