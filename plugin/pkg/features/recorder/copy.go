package recorder

import (
	"context"
	"sort"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// due says whether the entity's history is to be read, and from when: it is new, its state isn't the recorded one, the
// recorder was stopped (the entity was last seen long ago) or it has been Reconcile since the last read.
func (r *Recorder) due(e Entity, row db.Entity, known bool, last db.Transition, now, earliest time.Time) (from time.Time, need bool) {
	if !known {
		return earliest, true
	}
	// The read goes on from the last full read, which the database has, so a restart or a settings save (a new
	// instance) neither forgets it is due nor moves it
	from = later(row.ReconciledAt.Add(-overlap), earliest)
	switch {
	case last.New != stateOf(e.State):
		return from, true
	case now.Sub(row.LastSeen) > 3*r.Every:
		return from, true // stopped for a while: what changed and changed back is only in the source
	case now.Sub(row.ReconciledAt) >= r.Reconcile:
		return from, true
	}
	return from, false
}

// stateOf is the state, Unknown for an entity the source gives none.
func stateOf(s string) string {
	if s == "" {
		return db.Unknown
	}
	return s
}

func (r *Recorder) copyEntity(ctx context.Context, model string, e Entity, from, now time.Time, last db.Transition) error {
	h, err := r.Source.EntityHistory(ctx, model, e.ID, from, now)
	r.mu.Lock()
	r.calls.entityReads++
	r.mu.Unlock()
	if err != nil {
		return err
	}
	var ts []db.Transition
	sort.SliceStable(h.Transitions, func(i, j int) bool { return h.Transitions[i].At.Before(h.Transitions[j].At) })
	// An entity with nothing recorded yet starts in the state it had at the start of the copy, which a later change
	// is read against
	if last.Model == "" {
		start := stateOf(h.Start)
		if h.Start == "" && len(h.Transitions) > 0 {
			start = stateOf(h.Transitions[0].Previous)
		} else if h.Start == "" {
			start = stateOf(e.State)
		}
		ts = append(ts, db.Transition{Model: model, Entity: e.ID, At: from, New: start})
	}
	for _, t := range h.Transitions {
		t.Model, t.Entity = model, e.ID
		if t.New == "" {
			continue
		}
		ts = append(ts, t)
	}
	return r.Store.RecordTransitions(ctx, ts)
}

// signalsDue says whether the signals are to be read: the entity's history was, or a signal's state isn't the recorded
// one and the read for that listed state wasn't made yet (a signal the source lists in a state its history doesn't
// have is not read again each look).
func (r *Recorder) signalsDue(model string, e Entity, last map[string]db.SignalPoint, entityDue bool, now time.Time) bool {
	if entityDue {
		return len(e.Signals) > 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sg := range e.Signals {
		if p, ok := last[sg.Name]; ok && p.State == stateOf(sg.State) {
			continue
		}
		if t, ok := r.tried[sigKey(model, e.ID, sg.Name)]; ok && t.state == stateOf(sg.State) && now.Sub(t.at) < r.Reconcile {
			continue
		}
		return true
	}
	return false
}

func sigKey(model, entity, signal string) string { return model + "\x00" + entity + "\x00" + signal }

// copySignals stores the points where each signal's state changes, found in the source's history of the signal.
func (r *Recorder) copySignals(ctx context.Context, model string, e Entity, from, now time.Time) error {
	var out []db.SignalPoint
	for _, s := range e.Signals {
		pts, err := r.Source.SignalHistory(ctx, model, e.ID, s.Name, from, now)
		r.mu.Lock()
		r.calls.signalReads++
		r.mu.Unlock()
		if err != nil {
			return err
		}
		sort.SliceStable(pts, func(i, j int) bool { return pts[i].At.Before(pts[j].At) })
		// The state the read starts in is the one at from, not the latest: later points are read again
		prev := ""
		p, ok, err := r.Store.LastSignalPoint(ctx, model, e.ID, s.Name, from)
		if err != nil {
			return err
		}
		if ok {
			prev = p.State
		}
		r.mu.Lock()
		r.tried[sigKey(model, e.ID, s.Name)] = triedSignal{state: stateOf(s.State), at: now}
		r.mu.Unlock()
		for _, p := range pts {
			if p.State == "" || p.State == prev {
				continue
			}
			prev = p.State
			out = append(out, db.SignalPoint{Model: model, Entity: e.ID, Signal: s.Name, At: p.At, State: p.State, Value: p.Value})
		}
	}
	return r.Store.RecordSignalPoints(ctx, out)
}
