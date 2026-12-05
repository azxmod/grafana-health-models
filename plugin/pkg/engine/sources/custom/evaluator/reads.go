package evaluator

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// StatesStaleAfter is how old stored states may be and still be served by an instance that doesn't evaluate: the
// evaluating instance saves every step, and another takes over within the state lease (30 s), so older states mean
// nothing evaluates, and the model is not ready as it is not after a start.
const StatesStaleAfter = 2 * time.Minute

// States are the entities' statuses, ErrNotReady until every signal of the model has a result. An evaluator that has
// not got there (a replica that doesn't hold the state, a new holder in its first round) answers with the states the
// evaluating instance saved in the store, while they are fresh (StatesStaleAfter).
func (e *Evaluator) States(ctx context.Context, model string) (map[string]custom.EntityStatus, error) {
	e.mu.Lock()
	em := e.models[model]
	if em != nil && em.ready {
		out := e.statesLocked(em)
		e.mu.Unlock()
		return out, nil
	}
	loads := e.loadsLocked(model)
	loadErr := ""
	if em != nil {
		loadErr = em.loadErr
	}
	e.mu.Unlock()
	if !loads {
		// The datasource loaded a model this evaluator doesn't have: not a matter of time
		return nil, fmt.Errorf("the app doesn't have the custom health model %q (custom_models_dir must be the same for the app and the datasource)", model)
	}
	if st, _, err := e.savedStates(ctx, model); err == nil {
		return st, nil
	}
	if loadErr != "" {
		return nil, fmt.Errorf("the state store of custom health model %q can't be read: %s", model, loadErr)
	}
	return nil, custom.ErrNotReady
}

// savedStates are the states the evaluating instance saved and when they were evaluated, while they are fresh
// (StatesStaleAfter); ErrNotReady when there are none, the store keeps none or they are older.
func (e *Evaluator) savedStates(ctx context.Context, model string) (map[string]custom.EntityStatus, time.Time, error) {
	ss, ok := e.store.(StateStore)
	if !ok {
		return nil, time.Time{}, custom.ErrNotReady
	}
	st, at, found, err := ss.LoadStates(ctx, model)
	if err != nil || !found || e.now().Sub(at) > StatesStaleAfter {
		return nil, time.Time{}, custom.ErrNotReady
	}
	return st, at, nil
}

// statesLocked is the model's entities' statuses from memory.
func (e *Evaluator) statesLocked(em *evalModel) map[string]custom.EntityStatus {
	out := map[string]custom.EntityStatus{}
	for k, s := range em.signals {
		ent, sig, _ := strings.Cut(k, "/")
		st := out[ent]
		if st.Signals == nil {
			st.Signals = map[string]healthmodels.SignalStatus{}
		}
		if s.ran {
			st.Signals[sig] = s.status
		}
		out[ent] = st
	}
	for name, ns := range em.nested {
		st := out[name]
		if st.Signals == nil {
			st.Signals = map[string]healthmodels.SignalStatus{}
		}
		st.Signals[format.NestedSignal(name)] = ns
		out[name] = st
	}
	// The model of another source that an entity nests, as found (the datasource opens its graph under the entity)
	// and since when it can't be read
	for name, n := range em.nestedRefs {
		st := out[name]
		r := e.external[n]
		st.NestedModel, st.NestedSince = r.ModelID, r.failingSince
		out[name] = st
	}
	for name, ee := range em.entities {
		st := out[name]
		st.State, st.Changed = ee.state, ee.changed
		out[name] = st
	}
	for name, st := range out {
		if st.State == "" {
			st.State = "Unknown"
			out[name] = st
		}
	}
	return out
}

// EntityHistory is the entity's state at from (its last change before), its changes in (from, to] and its state at to.
func (e *Evaluator) EntityHistory(ctx context.Context, model, entity string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	before, ok, err := e.store.Last(ctx, model, entity, "", from)
	if err != nil {
		return "", nil, "", err
	}
	cs, err := e.store.Changes(ctx, model, entity, "", from, to)
	if err != nil {
		return "", nil, "", err
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Time.Before(cs[j].Time) })
	start := "Unknown"
	if ok {
		start = before.State
	}
	end := start
	var tr []healthmodels.Transition
	for _, c := range cs {
		if !c.Time.After(from) {
			continue // the one Last has
		}
		end = c.State
		tr = append(tr, healthmodels.Transition{OccurredAt: c.Time, PreviousState: c.Previous, NewState: c.State, Reason: c.Reason})
	}
	return start, tr, end, nil
}

// SignalHistory is the signal's stored points, oldest first: the last one before from, those in (from, to], and the
// latest result when it is in range (so a signal that hasn't changed has a point to draw).
func (e *Evaluator) SignalHistory(ctx context.Context, model, entity, signal string, from, to time.Time) ([]healthmodels.SignalPoint, error) {
	var pts []healthmodels.SignalPoint
	before, ok, err := e.store.Last(ctx, model, entity, signal, from)
	if err != nil {
		return nil, err
	}
	if ok {
		pts = append(pts, healthmodels.SignalPoint{OccurredAt: before.Time, HealthState: before.State, Value: before.Value})
	}
	cs, err := e.store.Changes(ctx, model, entity, signal, from, to)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].Time.Before(cs[j].Time) })
	for _, c := range cs {
		if c.Time.After(from) {
			pts = append(pts, healthmodels.SignalPoint{OccurredAt: c.Time, HealthState: c.State, Value: c.Value})
		}
	}
	// The latest result: this evaluator's own while it has one (also in its first round, before the model is ready),
	// else the saved one of the instance that evaluates
	var latest *healthmodels.SignalStatus
	e.mu.Lock()
	if em := e.models[model]; em != nil {
		if s := em.signals[entity+"/"+signal]; s != nil && s.ran {
			latest = &s.status
		}
	}
	e.mu.Unlock()
	if latest == nil {
		if st, err := e.States(ctx, model); err == nil {
			if s, ok := st[entity].Signals[signal]; ok {
				latest = &s
			}
		}
	}
	if latest != nil && !latest.ReportedAt.IsZero() && !latest.ReportedAt.After(to) && !latest.ReportedAt.Before(from) {
		pts = append(pts, healthmodels.SignalPoint{OccurredAt: latest.ReportedAt, HealthState: latest.HealthState, Value: latest.Value})
	}
	return pts, nil
}

// loadsLocked is whether the evaluator's source has the model loaded.
func (e *Evaluator) loadsLocked(model string) bool {
	for _, m := range e.src.Loaded(context.Background()) {
		if m.Model.Name == model {
			return true
		}
	}
	return false
}
