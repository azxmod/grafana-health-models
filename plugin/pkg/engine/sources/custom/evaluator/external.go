package evaluator

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

const (
	// externalEvery is how often the roots of the models of other sources are read: they come from the source's poll
	// (the datasource answers from its snapshot), which looks once a minute.
	externalEvery = 15 * time.Second
	// externalTimeout bounds one round of reads, so a slow source never holds the evaluation.
	externalTimeout = 5 * time.Second
	// externalGrace is how many reads in a row may fail before the entity goes Unknown: the last good state stands
	// meanwhile, so one failed read doesn't write a change to Unknown and back (and a card).
	externalGrace = 2
)

// RootRead is what a Remote read of one nested model gave: its ID, the state of its root and the source's label, or
// why it can't be read.
type RootRead struct {
	ModelID string
	State   string
	// Source is the source's label ("Azure Monitor"), "" when unknown
	Source string
	// Err is why the model has no state ("" when it has one): it isn't there, is ambiguous, or its source can't be read.
	Err string
}

// Remote reads the root states of the models of other sources that custom entities nest (nests.source), through the
// datasource's reads of the source (its poll's snapshot), so a nested model costs no call the poll doesn't make.
type Remote interface {
	RootStates(ctx context.Context, refs []healthmodels.Nesting) map[healthmodels.Nesting]RootRead
}

// SetRemote is where the models of other sources are read. Without it an entity that nests one is Unknown.
func (e *Evaluator) SetRemote(r Remote) {
	e.mu.Lock()
	e.remote = r
	e.mu.Unlock()
}

// externalRead is the last read of a nested model of another source: failures is how many reads in a row failed,
// failingSince when the entity went Unknown for it (zero while the last good state stands).
type externalRead struct {
	RootRead
	failures     int
	failingSince time.Time
}

// NestingProblem is an entity whose nested model of another source can't be read: its state is Unknown.
type NestingProblem struct {
	// ModelID is the custom model's ID, Entity the entity's name and Label its display name
	ModelID, Entity, Label string
	// Nests names the nested model as the file does (its name or ID)
	Nests  string
	Reason string
	Since  time.Time
}

// NestingProblems are the entities that nest a model of another source that can't be read, for Diagnostics: read
// from the states, so every replica has them.
func (e *Evaluator) NestingProblems(ctx context.Context) []NestingProblem {
	var out []NestingProblem
	for _, m := range e.src.Loaded(ctx) {
		var st map[string]custom.EntityStatus
		for _, ent := range m.Entities {
			n, ok := m.External(ent.Name)
			if !ok {
				continue
			}
			if st == nil {
				var err error
				if st, err = e.States(ctx, m.Model.Name); err != nil {
					break
				}
			}
			s := st[ent.Name]
			if reason := s.Signals[format.NestedSignal(ent.Name)].Error; reason != "" {
				out = append(out, NestingProblem{ModelID: format.Prefix + m.Model.Name, Entity: ent.Name, Label: entityTitle(m, ent.Name),
					Nests: cmpOr(n.Name, n.ModelID), Reason: reason, Since: s.NestedSince})
			}
		}
	}
	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// readExternal starts, when one is due and none is running, a read of the root of every model of another source that
// a loaded model nests. The read runs on its own, bounded by externalTimeout, and the evaluation uses the last result:
// a slow source never holds the models' evaluation or their saved states.
func (e *Evaluator) readExternal(ctx context.Context, loaded []*format.Model, now time.Time) {
	var refs []healthmodels.Nesting
	seen := map[healthmodels.Nesting]bool{}
	for _, m := range loaded {
		for _, ent := range m.Entities {
			if n, ok := m.External(ent.Name); ok && !seen[n] {
				seen[n] = true
				refs = append(refs, n)
			}
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for n := range e.external {
		if !seen[n] {
			delete(e.external, n)
		}
	}
	if len(refs) == 0 {
		return
	}
	if e.external == nil {
		e.external = map[healthmodels.Nesting]externalRead{}
	}
	if e.remote == nil {
		for _, n := range refs {
			if _, ok := e.external[n]; !ok {
				e.external[n] = externalRead{RootRead: RootRead{Err: "the app can't read the models of other sources"}, failures: externalGrace, failingSince: now}
			}
		}
		return
	}
	due := now.Sub(e.extAt) >= externalEvery
	for _, n := range refs {
		if _, ok := e.external[n]; !ok {
			due = true
		}
	}
	if !due || e.extBusy {
		return
	}
	e.extBusy, e.extAt = true, now
	r := e.remote
	e.extWG.Add(1)
	go func() {
		defer e.extWG.Done()
		rctx, cancel := context.WithTimeout(ctx, externalTimeout)
		defer cancel()
		reads := r.RootStates(rctx, refs)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.extBusy = false
		if ctx.Err() != nil {
			return
		}
		for _, n := range refs {
			rr, ok := reads[n]
			if !ok {
				rr = RootRead{Err: "the models of the source " + n.Source + " were not read in time"}
			}
			e.external[n] = e.nextExternalLocked(e.external[n], rr, now)
		}
	}()
}

// nextExternalLocked is the read after old and the new result rr: a success replaces it; a failure keeps the last
// good state for externalGrace-1 reads, then the entity is Unknown (since the read that made it).
func (e *Evaluator) nextExternalLocked(old externalRead, rr RootRead, now time.Time) externalRead {
	if rr.Err == "" {
		return externalRead{RootRead: rr}
	}
	failures := old.failures + 1
	if old.Err == "" && old.State != "" && failures < externalGrace {
		old.failures = failures
		return old
	}
	since := old.failingSince
	if since.IsZero() {
		since = now
	}
	return externalRead{RootRead: rr, failures: failures, failingSince: since}
}

// externalStatusLocked is the nested signal of an entity that nests a model of another source: its root's state, or
// Unknown with why it can't be read.
func (e *Evaluator) externalStatusLocked(n healthmodels.Nesting) healthmodels.SignalStatus {
	ss := healthmodels.SignalStatus{HealthState: "Unknown", ReportedAt: e.now()}
	r, ok := e.external[n]
	switch {
	case !ok:
		ss.Error = "the health model " + cmpOr(n.Name, n.ModelID) + " has not been read yet"
	case r.Err != "":
		ss.Error = r.Err
	default:
		ss.HealthState = r.State
	}
	return ss
}
