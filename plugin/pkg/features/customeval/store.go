package customeval

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// dbStore keeps the custom models' state changes in the plugin's database (hm_history for an entity's, hm_signal_history
// for a signal's, hm_entities for the model's entities and when they were last evaluated). h is the database, or why
// there is none yet: the evaluator keeps its changes and tries again. The evaluator names a model by its name (the
// file's); the tables key it by its ID, as every other table does (custom/online-shop): the store adds the prefix on
// the way in and drops it on the way out.
type dbStore struct {
	h func() (*db.DB, error)
}

var _ evaluator.StateStore = dbStore{}

// modelID is the model's ID, the key of the tables.
func modelID(name string) string { return format.Prefix + name }

// Write stores the change; the same one again (an overlapping instance, a retried write) stores nothing.
func (s dbStore) Write(ctx context.Context, c evaluator.Change) error {
	d, err := s.h()
	if err != nil {
		return err
	}
	if c.Signal != "" {
		return d.RecordSignalPoints(ctx, []db.SignalPoint{{Model: modelID(c.Model), Entity: c.Entity, Signal: c.Signal, At: c.Time,
			State: c.State, Value: c.Value, Context: c.Reason}})
	}
	return d.RecordTransitions(ctx, []db.Transition{{Model: modelID(c.Model), Entity: c.Entity, At: c.Time, Previous: c.Previous, New: c.State, Reason: c.Reason}})
}

// Changes are the changes with from < time <= to, oldest first.
func (s dbStore) Changes(ctx context.Context, model, entity, signal string, from, to time.Time) ([]evaluator.Change, error) {
	d, err := s.h()
	if err != nil {
		return nil, err
	}
	var out []evaluator.Change
	if signal != "" {
		ps, err := d.SignalPoints(ctx, modelID(model), entity, signal, from, to)
		for _, p := range ps {
			out = append(out, signalChange(p))
		}
		return out, err
	}
	ts, err := d.Transitions(ctx, modelID(model), entity, from, to)
	for _, t := range ts {
		out = append(out, entityChange(t))
	}
	return out, err
}

// Last is the newest change at or before the time.
func (s dbStore) Last(ctx context.Context, model, entity, signal string, before time.Time) (evaluator.Change, bool, error) {
	d, err := s.h()
	if err != nil {
		return evaluator.Change{}, false, err
	}
	if signal != "" {
		p, ok, err := d.LastSignalPoint(ctx, modelID(model), entity, signal, before)
		return signalChange(p), ok, err
	}
	t, ok, err := d.LastTransition(ctx, modelID(model), entity, before)
	return entityChange(t), ok, err
}

func entityChange(t db.Transition) evaluator.Change {
	return evaluator.Change{Time: t.At, Model: strings.TrimPrefix(t.Model, format.Prefix), Entity: t.Entity, Previous: t.Previous, State: t.New, Reason: t.Reason}
}

func signalChange(p db.SignalPoint) evaluator.Change {
	return evaluator.Change{Time: p.At, Model: strings.TrimPrefix(p.Model, format.Prefix), Entity: p.Entity, Signal: p.Signal, State: p.State, Value: p.Value, Reason: p.Context}
}

// Seen records the model's entities as evaluated at the time: a new entity's history is complete from then on.
func (s dbStore) Seen(ctx context.Context, model string, at time.Time, entities []evaluator.EntityInfo) error {
	d, err := s.h()
	if err != nil {
		return err
	}
	rows := make([]db.Entity, len(entities))
	for i, e := range entities {
		rows[i] = db.Entity{Model: modelID(model), ID: e.Name, DisplayName: e.DisplayName, Objective: e.Objective, Parent: e.Parent, FirstSeen: at, LastSeen: at}
	}
	return d.SeenEntities(ctx, rows)
}

// Evaluated is when the model's entities were last recorded as evaluated.
func (s dbStore) Evaluated(ctx context.Context, model string) (time.Time, bool, error) {
	d, err := s.h()
	if err != nil {
		return time.Time{}, false, err
	}
	return d.LastSeen(ctx, modelID(model))
}

// statesKind is the kind of the hm_snapshots rows that hold a model's current states (the Azure source's polls use
// kinds model and models): one row per model, replaced each step by the instance that evaluates, read by every instance.
const statesKind = "custom-states"

// KeepStates forgets the saved states of the models not in the list.
func (s dbStore) KeepStates(ctx context.Context, models []string) error {
	d, err := s.h()
	if err != nil {
		return err
	}
	keep := make([]string, len(models))
	for i, m := range models {
		keep[i] = modelID(m)
	}
	return d.KeepSnapshots(ctx, statesKind, keep)
}

// SaveStates replaces the model's current states, evaluated at the time.
func (s dbStore) SaveStates(ctx context.Context, model string, at time.Time, states map[string]custom.EntityStatus) error {
	d, err := s.h()
	if err != nil {
		return err
	}
	b, err := json.Marshal(states)
	if err != nil {
		return err
	}
	return d.SaveSnapshot(ctx, db.Snapshot{Kind: statesKind, Model: modelID(model), Body: string(b), ReadAt: at})
}

// LoadStates is the states last saved and their time; ok is false when there are none.
func (s dbStore) LoadStates(ctx context.Context, model string) (map[string]custom.EntityStatus, time.Time, bool, error) {
	d, err := s.h()
	if err != nil {
		return nil, time.Time{}, false, err
	}
	snap, ok, err := d.Snapshot(ctx, statesKind, modelID(model))
	if err != nil || !ok {
		return nil, time.Time{}, false, err
	}
	var st map[string]custom.EntityStatus
	if err := json.Unmarshal([]byte(snap.Body), &st); err != nil {
		return nil, time.Time{}, false, err
	}
	return st, snap.ReadAt, true, nil
}
