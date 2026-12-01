package recorder

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Entity is an entity of a model as the source lists it now.
type Entity struct {
	ID, DisplayName string
	Objective       *float64
	Parent          string
	State           string
	// Commitment: the entity has a health objective and isn't the model's root; its signals' changes are recorded too
	Commitment bool
	Signals    []Signal
}

// Signal is a signal's state as the source lists it now.
type Signal struct {
	Name, State string
	Value       *float64
}

// Point is one point of a signal's history.
type Point struct {
	At    time.Time
	State string
	Value *float64
}

// History is an entity's history as the source has it: its state at the start of the range and the transitions in it.
type History struct {
	Start       string
	Transitions []db.Transition
}

// Source is where the history comes from: the datasource's record queries over the models of the sources that keep
// their own history.
type Source interface {
	Models(ctx context.Context) (ModelList, error)
	Entities(ctx context.Context, model string) (Listing, error)
	EntityHistory(ctx context.Context, model, entity string, from, to time.Time) (History, error)
	SignalHistory(ctx context.Context, model, entity, signal string, from, to time.Time) ([]Point, error)
}

// ModelList is the models to look at (every datasource's, a model once), and each datasource's own list of them as it
// reads it back (Snapshots by datasource UID, opaque here: none for a source with nothing to keep).
type ModelList struct {
	IDs       []string
	Snapshots map[string][]byte
	// Complete: every datasource answered, so a model or datasource missing from the lists is gone, and its snapshot is
	// forgotten (a list missing a datasource that failed would forget what that datasource still serves)
	Complete bool
}

// Listing is a model's entities as the source lists them now, and what the source keeps of the read for the
// datasource to answer from (Snapshot: opaque here, nil for none).
type Listing struct {
	Entities []Entity
	Snapshot []byte
}

// Store is the database the history goes to (*db.DB).
type Store interface {
	Entities(ctx context.Context, model string) (map[string]db.Entity, error)
	LastStates(ctx context.Context, model string) (map[string]db.Transition, error)
	LastSignalStates(ctx context.Context, model string) (map[string]map[string]db.SignalPoint, error)
	LastSignalPoint(ctx context.Context, model, entity, signal string, t time.Time) (db.SignalPoint, bool, error)
	RecordTransitions(ctx context.Context, ts []db.Transition) error
	RecordSignalPoints(ctx context.Context, ps []db.SignalPoint) error
	SeenEntities(ctx context.Context, es []db.Entity) error
	Prune(ctx context.Context, before time.Time) (int64, error)
	SaveSnapshot(ctx context.Context, s db.Snapshot) error
	KeepSnapshots(ctx context.Context, kind string, keep []string) error
	// ForgetSettledOfGone drops the settled reads of the models of the kind that are not in keep (before KeepSnapshots)
	ForgetSettledOfGone(ctx context.Context, kind string, keep []string) error
}

// Recorder copies a source's history into the database: the first time it sees a model the last Depth of it, then
// whatever changed, and after a stop what happened while it was not running.
type Recorder struct {
	Source Source
	Store  Store
	// Every is how often a model is looked at (its entities listed: the source's cheap read).
	Every time.Duration
	// Reconcile is how often an entity's history is read again even when its state is as recorded, to find what
	// changed and changed back between two looks.
	Reconcile time.Duration
	// Depth is how far back the source keeps history; the first copy goes back that far. SignalDepth is how far back
	// signal changes are read at first and after a stop.
	Depth, SignalDepth time.Duration
	// Retention is how long the history is kept (the app's setting); Prune runs hourly.
	Retention func() time.Duration

	now func() time.Time

	mu        sync.Mutex
	tried     map[string]triedSignal        // model, entity and signal: the last read of a signal whose state disagreed with the record
	failures  map[string]int                // model: rounds in a row that failed
	failed    map[string]db.RecorderFailure // model: the first failure of the rounds in a row and the last error
	next      map[string]time.Time          // model: not looked at before
	calls     callStats
	lastPrune time.Time
	logged    time.Time
}

// triedSignal is a signal read because its listed state wasn't the recorded one: until the listed state changes (or
// Reconcile passes) reading again would find the same, so the signal is not read each look.
type triedSignal struct {
	state string
	at    time.Time
}

type callStats struct{ listings, entityReads, signalReads int }

const (
	// overlap is how far before the recorded time a read starts, for points that arrive late; storing is idempotent
	overlap = 5 * time.Minute
	// maxBackoff is the longest the history's copy of a failing model waits; its read isn't backed off
	maxBackoff = 15 * time.Minute
)

// New is a recorder with the defaults: a look every minute, an entity's history read again every 30 minutes, 30 days
// back (Azure's retention, less a margin) and 24 h of signal changes.
func New(src Source, st Store, retention func() time.Duration) *Recorder {
	return &Recorder{Source: src, Store: st, Every: time.Minute, Reconcile: 30 * time.Minute, Depth: 30*24*time.Hour - 10*time.Minute,
		SignalDepth: 24 * time.Hour, Retention: retention, now: time.Now,
		tried: map[string]triedSignal{}, failures: map[string]int{}, failed: map[string]db.RecorderFailure{}, next: map[string]time.Time{}}
}

// Reset forgets what the recorder holds in memory: after it lost the state and took it back, another instance may
// have recorded meanwhile, so what is due comes from the database again.
func (r *Recorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tried, r.failures, r.next = map[string]triedSignal{}, map[string]int{}, map[string]time.Time{}
	r.failed = map[string]db.RecorderFailure{}
}

// Run makes a round, then another every Every, until ctx ends.
func (r *Recorder) Run(ctx context.Context) {
	for {
		r.Round(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.Every):
		}
	}
}

// Round looks at every model that is due, and prunes now and then.
func (r *Recorder) Round(ctx context.Context) {
	defer r.logCalls()
	defer r.prune(ctx)
	list, err := r.Source.Models(ctx)
	if err == nil && len(list.Snapshots) > 0 {
		err = r.keepList(ctx, list)
	}
	if err != nil {
		if ctx.Err() == nil {
			log.DefaultLogger.Warn("The history recorder can't list the models", "error", err)
			r.failList(err)
		}
		return
	}
	r.mu.Lock()
	delete(r.failed, listKey)
	r.mu.Unlock()
	for _, m := range list.IDs {
		if ctx.Err() != nil {
			return
		}
		// The read of the model and its snapshot are made every round; only the history's copy backs off
		r.mu.Lock()
		due := !r.now().Before(r.next[m])
		r.mu.Unlock()
		err := r.recordModel(ctx, m, due)
		r.mu.Lock()
		var re *readError
		switch {
		case err == nil && !due:
			// read; the copy is waiting out its back-off, and what failed stays reported
		case err == nil:
			delete(r.failures, m)
			delete(r.failed, m)
			delete(r.next, m)
		case ctx.Err() != nil:
		default:
			n := r.failures[m] + 1
			r.failures[m] = n
			f := r.failed[m]
			if f.Since.IsZero() {
				f.Since = r.now()
			}
			f.Read = errors.As(err, &re)
			f.Rounds, f.Error, f.At = n, err.Error(), r.now()
			r.failed[m] = f
			if f.Read {
				// the read is tried again next round, whatever the copy's back-off
				log.DefaultLogger.Warn("The history recorder can't read a model", "error", err)
			} else {
				// ARM throttles and fails for a while: copy less, up to maxBackoff, and again from where it stopped
				wait := min(r.Every<<min(n, 10), maxBackoff)
				r.next[m] = r.now().Add(wait)
				log.DefaultLogger.Warn("The history recorder failed to copy a model; trying again later", "wait", wait, "error", err)
			}
		}
		r.mu.Unlock()
	}
}

func (r *Recorder) logCalls() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.logged.IsZero() {
		r.logged = r.now()
	}
	if r.now().Sub(r.logged) < time.Hour {
		return
	}
	log.DefaultLogger.Info("History recorder, queries to the source in the last hour", "listings", r.calls.listings,
		"entityHistories", r.calls.entityReads, "signalHistories", r.calls.signalReads)
	r.calls, r.logged = callStats{}, r.now()
}

func (r *Recorder) prune(ctx context.Context) {
	r.mu.Lock()
	due := r.now().Sub(r.lastPrune) >= time.Hour
	if due {
		r.lastPrune = r.now()
	}
	r.mu.Unlock()
	if !due || r.Retention == nil || r.Retention() <= 0 {
		return
	}
	if n, err := r.Store.Prune(ctx, r.now().Add(-r.Retention())); err != nil {
		if ctx.Err() == nil {
			log.DefaultLogger.Warn("Pruning the history failed", "error", err)
		}
	} else if n > 0 {
		log.DefaultLogger.Info("Pruned the history past its retention", "rows", n)
	}
}

// recordModel copies one model's history. An entity that can't be read is left for the next round (its sighting is
// not stored), the others are stored; the error says the round wasn't complete.
func (r *Recorder) recordModel(ctx context.Context, model string, copyDue bool) error {
	listing, err := r.Source.Entities(ctx, model)
	r.mu.Lock()
	r.calls.listings++
	r.mu.Unlock()
	if err != nil {
		return &readError{err}
	}
	// What the datasource answers from, stored first: the history's copy below may fail or wait, the states are current
	if listing.Snapshot != nil {
		if err := r.Store.SaveSnapshot(ctx, db.Snapshot{Kind: healthmodels.SnapshotModel, Model: model, Body: string(listing.Snapshot), ReadAt: r.now()}); err != nil {
			return &readError{err}
		}
	}
	if !copyDue {
		return nil
	}
	ents := listing.Entities
	known, err := r.Store.Entities(ctx, model)
	if err != nil {
		return err
	}
	last, err := r.Store.LastStates(ctx, model)
	if err != nil {
		return err
	}
	lastSig, err := r.Store.LastSignalStates(ctx, model)
	if err != nil {
		return err
	}
	now := r.now()
	earliest := now.Add(-r.Depth)
	var seen []db.Entity
	var firstErr error
	for _, e := range ents {
		row, isKnown := known[e.ID]
		from, need := r.due(e, row, isKnown, last[e.ID], now, earliest)
		sigNeed := e.Commitment && r.signalsDue(model, e, lastSig[e.ID], need, now)
		first, reconciled := row.FirstSeen, row.ReconciledAt
		if !isKnown {
			first = earliest
		}
		if need {
			reconciled = now
			if err := r.copyEntity(ctx, model, e, from, now, last[e.ID]); err != nil {
				firstErr = firstOf(firstErr, err)
				continue
			}
		}
		if sigNeed {
			if err := r.copySignals(ctx, model, e, later(from, now.Add(-r.SignalDepth)), now); err != nil {
				firstErr = firstOf(firstErr, err)
				continue
			}
		}
		seen = append(seen, db.Entity{Model: model, ID: e.ID, DisplayName: e.DisplayName, Objective: e.Objective, Parent: e.Parent,
			FirstSeen: first, LastSeen: now, ReconciledAt: reconciled})
	}
	if err := r.Store.SeenEntities(ctx, seen); err != nil {
		return err
	}
	return firstErr
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func firstOf(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
