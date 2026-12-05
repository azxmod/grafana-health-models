package healthmodels

import (
	"context"
	"encoding/json"
	"time"
)

// The plugin's own record of the health history (its database, docs/contributing/design/database.md): custom models write it
// themselves; a source whose history lives in the source (Azure) has it copied by the app's recorder.

// HistoryCopier is a source whose entity history is in the source, which the app copies into the plugin's database.
type HistoryCopier interface {
	// SourceEntityHistory is EntityHistory read from the source itself, never from the plugin's own record: what the
	// recorder copies.
	SourceEntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (startState string, transitions []Transition, endState string, err error)
}

// Recorded is the plugin's record of an entity's history over a range.
type Recorded struct {
	// Start is the entity's state at the range's start (its last transition at or before), Transitions the changes in
	// (from, to] and End the state after the last of them
	Start       string
	Transitions []Transition
	End         string
	// OK is false when the record doesn't cover the range: the entity isn't recorded from the range's start on, or the
	// recorder is far behind. The source answers itself then.
	OK bool
	// First is where the entity's record is complete from, Through up to when the recorder has confirmed it. The record
	// may lack what happened after Through: a range that ends later needs the source's tail.
	First, Through time.Time
}

// RecordedHistory reads the plugin's record of an entity's history (the app's resource over HTTP).
type RecordedHistory interface {
	RecordedEntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (Recorded, error)
}

// RecordedHistoryUser is a source that reads its entity history from the plugin's record when that covers the range.
type RecordedHistoryUser interface {
	SetRecordedHistory(r RecordedHistory)
}

// A source that is slow or limited to read (Azure: the REST API, a call per read and throttled) is read by a poll
// that keeps the plugin's database current; the datasource answers the current-state queries (model list, entities,
// relationships, states, signals) from there, so the number of viewers doesn't change how often the source is
// called (docs/contributing/design/azure-source.md#the-poll).

// SnapshotStaleAfter is how long a model's snapshot may go without a successful poll before its states are shown
// Unknown: an old state is a wrong answer after a while, and the Unknown says the plugin doesn't know.
const SnapshotStaleAfter = 10 * time.Minute

// The kinds of snapshot (what the app stores, opaque to it).
const (
	// SnapshotModels is the source's model list as one datasource lists it (JSON: []Model); its model is the datasource's UID.
	SnapshotModels = "models"
	// SnapshotModel is one model's entities and relationships (JSON: ModelSnapshot).
	SnapshotModel = "model"
)

// ModelSnapshot is what a poll reads of one model: its entities with their states and signals (the signal
// definitions' fields filled in) and its relationships.
type ModelSnapshot struct {
	Entities      []Entity       `json:"entities"`
	Relationships []Relationship `json:"relationships"`
}

// Polled is a source whose models are read by a poll (the app's recorder, through the datasource's record queries).
type Polled interface {
	// PollModels lists the models from the source itself, never from a snapshot.
	PollModels(ctx context.Context) ([]Model, error)
	// PollModel reads the model's entities (definitions filled in) and relationships from the source itself.
	PollModel(ctx context.Context, modelID string) (ModelSnapshot, error)
	// ReadAt is when the poll last read the model, false for a model it hasn't (the source then reads it itself).
	ReadAt(ctx context.Context, modelID string) (time.Time, bool)
}

// StoredSnapshot is a snapshot as the app stores it.
type StoredSnapshot struct {
	Body   json.RawMessage
	ReadAt time.Time
}

// Snapshots reads what the polls stored (the app's resource over HTTP).
type Snapshots interface {
	// Snapshot is the stored snapshot of the kind (SnapshotModels, SnapshotModel) and model; ok is false when there
	// is none yet.
	Snapshot(ctx context.Context, kind, modelID string) (s StoredSnapshot, ok bool, err error)
}

// SnapshotUser is a source that answers from the snapshots when it has them.
type SnapshotUser interface {
	SetSnapshots(s Snapshots)
}

// Stale says whether a snapshot read at readAt is too old to answer for the present at now.
func Stale(readAt, now time.Time) bool { return now.Sub(readAt) > SnapshotStaleAfter }

// Unknowns is the entities with every state Unknown: the model's states, its signals' and Resource Health's.
func (m ModelSnapshot) Unknowns() ModelSnapshot {
	out := ModelSnapshot{Relationships: m.Relationships, Entities: make([]Entity, len(m.Entities))}
	unknown := func(signals []Signal) {
		for i := range signals {
			signals[i].Status.HealthState = "Unknown"
		}
	}
	for i, e := range m.Entities {
		e.Properties.HealthState = "Unknown"
		// The signals slices are shared with m's: a snapshot is decoded afresh for each read, never kept
		g := e.Properties.SignalGroups
		if g.AzureResource != nil {
			unknown(g.AzureResource.Signals)
			if g.AzureResource.ResourceHealth != nil {
				g.AzureResource.ResourceHealth.Status.HealthState = "Unknown"
			}
		}
		if g.AzureLogAnalytics != nil {
			unknown(g.AzureLogAnalytics.Signals)
		}
		if g.AzureMonitorWorkspace != nil {
			unknown(g.AzureMonitorWorkspace.Signals)
		}
		if g.External != nil {
			unknown(g.External.Signals)
		}
		if g.Datasources != nil {
			unknown(g.Datasources.Signals)
		}
		out.Entities[i] = e
	}
	return out
}

type ruleReadKey struct{}

// AsRuleRead marks ctx as the read of an alert rule (the firedAlerts query): a read that decides whether alerts are
// raised or resolved. A source answers it from the source itself, never from a reuse of an earlier read or its failure,
// and the datasource gives it more time than a page's.
func AsRuleRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, ruleReadKey{}, true)
}

// IsRuleRead says whether ctx is a rule's read (AsRuleRead).
func IsRuleRead(ctx context.Context) bool { v, _ := ctx.Value(ruleReadKey{}).(bool); return v }

type backgroundReadKey struct{}

// AsBackgroundRead marks ctx as a read of the app's recorder (the record queries): work nobody waits at, which a source
// may hold back so that its pages and rules keep their share of what the source's service allows.
func AsBackgroundRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundReadKey{}, true)
}

// IsBackgroundRead says whether ctx is a recorder's read (AsBackgroundRead).
func IsBackgroundRead(ctx context.Context) bool {
	v, _ := ctx.Value(backgroundReadKey{}).(bool)
	return v
}
