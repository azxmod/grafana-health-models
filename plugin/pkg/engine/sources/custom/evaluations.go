package custom

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// ErrNotReady: the evaluator hasn't evaluated every signal of the model since it started (or the model is new).
// Reads that must not act on a partial picture (the alert rule's, which would resolve and then fire again) fail with
// it; the views show Unknown meanwhile. It is healthmodels.ErrNotReady, so the datasource tells it without
// knowing the source.
var ErrNotReady = healthmodels.ErrNotReady

// EntityStatus is what the evaluator knows of an entity: its state, since when, and its signals' statuses.
type EntityStatus struct {
	State   string                               `json:"state"`
	Changed time.Time                            `json:"changed"`
	Signals map[string]healthmodels.SignalStatus `json:"signals,omitempty"`
	// NestedModel is the ID of the model of another source that the entity stands for, as the evaluator found it by
	// the file's name ("" when it did not); NestedSince is since when that model can't be read (zero while it can).
	NestedModel string    `json:"nestedModel,omitempty"`
	NestedSince time.Time `json:"nestedSince,omitzero"`
}

// Evaluations is what the custom source reads from the evaluator (in the app; the datasource asks it over HTTP).
type Evaluations interface {
	// States are every entity's status, by entity name.
	States(ctx context.Context, model string) (map[string]EntityStatus, error)
	EntityHistory(ctx context.Context, model, entity string, from, to time.Time) (start string, transitions []healthmodels.Transition, end string, err error)
	SignalHistory(ctx context.Context, model, entity, signal string, from, to time.Time) ([]healthmodels.SignalPoint, error)
}

// EntityHistoryReply and SignalHistoryReply are the app's history resource's answers (the wire form of
// Evaluations' two history methods).
type EntityHistoryReply struct {
	Start       string                    `json:"start"`
	Transitions []healthmodels.Transition `json:"transitions"`
	End         string                    `json:"end"`
}

type SignalHistoryReply struct {
	Points []healthmodels.SignalPoint `json:"points"`
}
