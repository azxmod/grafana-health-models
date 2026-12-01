package recorder

import (
	"context"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// recordedStale is how far behind the recorder may be before the record no longer answers for the present: the
// datasource asks the source itself then.
const recordedStale = 5 * time.Minute

// RecordedHistoryReply is the answer of GET history/entity: Azure's getHistory shape from the plugin's database,
// the entity's state at from, its transitions in (from, to] and its state at to. Covered is false when the record
// can't answer for the range (see recordedHistory).
type RecordedHistoryReply struct {
	Start       string                    `json:"start"`
	Transitions []healthmodels.Transition `json:"transitions"`
	End         string                    `json:"end"`
	Covered     bool                      `json:"covered"`
	// First and Through are the entity's first_seen and last_seen: the record is complete from First and confirmed up to Through
	First   time.Time `json:"first"`
	Through time.Time `json:"through"`
}

// recordedHistory reads an entity's history from the database: the transitions in the window plus the last one before
// it. It covers the range when the entity is recorded from from on (its first_seen) and up to the present
// (its last_seen, unless to is further back): a model never recorded, or a recorder that stopped, is not covered.
func recordedHistory(ctx context.Context, d *db.DB, model, entity string, from, to, now time.Time) (RecordedHistoryReply, error) {
	e, ok, err := d.EntityRow(ctx, model, entity)
	if err != nil {
		return RecordedHistoryReply{}, err
	}
	if !ok || e.FirstSeen.After(from) || e.LastSeen.Before(minTime(to, now).Add(-recordedStale)) {
		return RecordedHistoryReply{Transitions: []healthmodels.Transition{}, First: e.FirstSeen, Through: e.LastSeen}, nil
	}
	before, found, err := d.LastTransition(ctx, model, entity, from)
	if err != nil {
		return RecordedHistoryReply{}, err
	}
	trs, err := d.Transitions(ctx, model, entity, from, to)
	if err != nil {
		return RecordedHistoryReply{}, err
	}
	r := RecordedHistoryReply{Start: db.Unknown, Covered: true, First: e.FirstSeen, Through: e.LastSeen, Transitions: make([]healthmodels.Transition, 0, len(trs))}
	if found {
		r.Start = before.New
	}
	r.End = r.Start
	for _, t := range trs {
		r.Transitions = append(r.Transitions, healthmodels.Transition{OccurredAt: t.At, PreviousState: t.Previous, NewState: t.New, Reason: t.Reason})
		r.End = t.New
	}
	return r, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// RegisterHistory is GET /history/entity?model&entity&from&to (RFC 3339): the datasource's read of the recorded
// history. Anyone who can use the app can read it, as the states are on every dashboard.
func RegisterHistory(mux *http.ServeMux, database func() (*db.DB, error)) {
	mux.HandleFunc("GET /history/entity", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		from, err1 := time.Parse(time.RFC3339Nano, q.Get("from"))
		to, err2 := time.Parse(time.RFC3339Nano, q.Get("to"))
		if err1 != nil || err2 != nil || q.Get("model") == "" || q.Get("entity") == "" {
			http.Error(w, "model, entity, from and to (RFC 3339) are required", http.StatusBadRequest)
			return
		}
		d, err := database()
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		rep, err := recordedHistory(r.Context(), d, q.Get("model"), q.Get("entity"), from, to, time.Now())
		reply.WriteJSON(w, rep, err)
	})
}
