package evaluator

import (
	"context"
	"encoding/json"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// Querier runs a signal's query on a Grafana datasource over [from, to] and returns the first series' values, oldest
// first. An error, or no values, leaves the signal Unknown.
type Querier func(ctx context.Context, ds healthmodels.DatasourceRef, query json.RawMessage, from, to time.Time) ([]float64, error)

// Change is one state change of an entity (Signal "") or of one of its signals, as stored.
type Change struct {
	Time     time.Time `json:"time"`
	Model    string    `json:"model"`
	Entity   string    `json:"entity"`
	Signal   string    `json:"signal,omitempty"`
	Previous string    `json:"previous"`
	State    string    `json:"state"`
	// Value is the signal's value at the change (nil for entities and for a signal without one).
	Value  *float64 `json:"value,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// EntityInfo is an entity of an evaluated model as the store keeps it besides its changes.
type EntityInfo struct {
	Name, DisplayName string
	Objective         *float64
	// Parent is the entity's first parent in the model, "" for the root
	Parent string
}

// Store keeps the state changes and when the model was last evaluated.
type Store interface {
	// Seen records that the model's entities were evaluated at the time (the evaluator calls it every few seconds).
	Seen(ctx context.Context, model string, at time.Time, entities []EntityInfo) error
	// Evaluated is when Seen was last called for the model; ok is false for a model never evaluated.
	Evaluated(ctx context.Context, model string) (at time.Time, ok bool, err error)
	Write(ctx context.Context, c Change) error
	// Changes are the changes of the entity (signal "": the entity's own) in [from, to], oldest first.
	Changes(ctx context.Context, model, entity, signal string, from, to time.Time) ([]Change, error)
	// Last is the newest change at or before the time, however old; ok is false when there is none.
	Last(ctx context.Context, model, entity, signal string, before time.Time) (c Change, ok bool, err error)
}

// StateStore is what a Store may also do: keep the model's current states where every instance reads them. The
// instance that evaluates saves them each step; an instance that doesn't (a second replica, or a holder that has not
// finished its first round) answers States from them. A Store without it serves only the evaluating instance.
type StateStore interface {
	// SaveStates replaces the model's current states, evaluated at the time.
	SaveStates(ctx context.Context, model string, at time.Time, states map[string]custom.EntityStatus) error
	// LoadStates is the states SaveStates last stored and their time; ok is false when there are none.
	LoadStates(ctx context.Context, model string) (states map[string]custom.EntityStatus, at time.Time, ok bool, err error)
	// KeepStates forgets the saved states of the models not in the list (the ones the evaluator loads).
	KeepStates(ctx context.Context, models []string) error
}
