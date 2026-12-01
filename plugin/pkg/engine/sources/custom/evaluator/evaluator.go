package evaluator

import (
	"context"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// The evaluator (docs/contributing/design/custom-health-models.md, "Evaluator"): every signal's datasource query runs on its refresh interval,
// the result goes through the signal's reducer and rules, states roll up the model's relationships, and every
// change of a signal's or an entity's state is stored (Store: Grafana annotations in the app).

// Evaluator evaluates the models its Source loads.
type Evaluator struct {
	src   *custom.Source
	query Querier
	store Store
	now   func() time.Time
	// Tick is how often it looks for signals that are due.
	Tick time.Duration

	mu sync.Mutex
	// every is how often the signals without a refreshInterval of their own run (SetDefaultInterval)
	every time.Duration
	// max caps every refresh interval (SetMaxInterval; 0: no cap)
	max    time.Duration
	models map[string]*evalModel
	// remote reads the models of other sources; external is the last read of each, extAt when
	remote   Remote
	external map[healthmodels.Nesting]externalRead
	extAt    time.Time
	extBusy  bool
	extWG    sync.WaitGroup
	pending  []Change // changes not stored yet
	// lastStep is when the last Step began (Status)
	lastStep time.Time
	// storeFailing is set while storing fails, so the failure is logged once
	storeFailing bool
	// statesFailing is the same for the current states (saveStates)
	statesFailing bool
	// keptStates is the set of models whose saved states were last kept (KeepStates)
	keptStates string
}

var _ custom.Evaluations = (*Evaluator)(nil)

const (
	// seenEvery is how often the store is told a model is being evaluated: the mark a restart reads.
	seenEvery = 10 * time.Second
	// statesRefresh is how often the current states are saved when nothing changed: the other instances take states
	// older than StatesStaleAfter for no evaluation, so it is well within it.
	statesRefresh = 30 * time.Second
	// resumeGap is how long after its last mark a model counts as not evaluated in between (a restart takes seconds).
	resumeGap = 30 * time.Second
	// notEvaluated is the reason of the transition to Unknown for the time the evaluator was stopped.
	notEvaluated = "not evaluated"
)

// maxPending bounds the changes kept for a store that keeps failing.
const maxPending = 1000

// NewEvaluator evaluates src's models, querying through q and recording in store.
func NewEvaluator(src *custom.Source, q Querier, store Store) *Evaluator {
	return &Evaluator{src: src, query: q, store: store, now: time.Now, Tick: 5 * time.Second, every: format.DefaultInterval, models: map[string]*evalModel{}}
}

// SetDefaultInterval sets how often the signals without a refreshInterval run (DefaultInterval until set; a value
// outside [MinInterval, MaxDefaultInterval] is ignored). It changes only when a signal is next due: a signal's
// definition, and so its stored states, don't depend on it.
func (e *Evaluator) SetDefaultInterval(d time.Duration) {
	if d < format.MinInterval || d > format.MaxDefaultInterval {
		return
	}
	e.mu.Lock()
	e.every = d
	e.mu.Unlock()
}

// SetMaxInterval caps every signal's refresh interval, its own and the default (0: no cap; below MinInterval:
// MinInterval). For local development and tests only (the ini key custom_max_interval), so a change in the data
// shows within seconds; like the default, it isn't part of a signal's definition.
func (e *Evaluator) SetMaxInterval(d time.Duration) {
	if d > 0 && d < format.MinInterval {
		d = format.MinInterval
	}
	e.mu.Lock()
	e.max = d
	e.mu.Unlock()
}

// refreshOfLocked is the signal's refresh interval: its own, else the default interval, within the cap.
func (e *Evaluator) refreshOfLocked(s healthmodels.Signal) time.Duration {
	d := e.every
	if own, ok := healthmodels.ParseDuration(s.RefreshInterval); ok && own > 0 {
		d = own
	}
	if e.max > 0 && d > e.max {
		d = e.max
	}
	return d
}

func (e *Evaluator) refreshOf(s healthmodels.Signal) time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.refreshOfLocked(s)
}

// Reset forgets the states, results and unstored changes in memory, so the next steps read the previous states from
// the store again. The app calls it each time the instance takes the state back: another instance evaluated meanwhile,
// and changes this one couldn't store before would land out of order or twice.
func (e *Evaluator) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.models = map[string]*evalModel{}
	e.pending = nil
}

// Run evaluates until ctx ends, then forgets what it evaluated: an instance that no longer evaluates answers from the
// states the one that does has saved.
func (e *Evaluator) Run(ctx context.Context) {
	defer e.Reset()
	for {
		e.Step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(e.Tick):
		}
	}
}

// Step runs the signals that are due (up to 8 queries at once), then settles the states and stores the changes.
func (e *Evaluator) Step(ctx context.Context) {
	now := e.now()
	type job struct {
		model  *format.Model
		entity string
		signal healthmodels.Signal
		key    string
		status healthmodels.SignalStatus
	}
	var jobs []*job
	loaded := e.src.Loaded(ctx)
	e.mu.Lock()
	live := map[string]bool{}
	for _, m := range loaded {
		name := m.Model.Name
		live[name] = true
		em := e.models[name]
		if em == nil {
			em = &evalModel{signals: map[string]*evalSignal{}, entities: map[string]*evalEntity{}}
			e.models[name] = em
		}
		keys := map[string]bool{}
		for _, ent := range m.Entities {
			for _, s := range ent.Properties.SignalGroups.AllSignals() {
				k := ent.Name + "/" + s.Name
				keys[k] = true
				es := em.signals[k]
				if es == nil {
					es = &evalSignal{}
					em.signals[k] = es
				}
				if def := definition(s); def != es.def {
					es.def, es.next = def, time.Time{}
				}
				if !now.Before(es.next) {
					jobs = append(jobs, &job{model: m, entity: ent.Name, signal: s, key: k})
				}
			}
		}
		for k := range em.signals {
			if !keys[k] {
				delete(em.signals, k)
			}
		}
		names := map[string]bool{}
		for _, ent := range m.Entities {
			names[ent.Name] = true
		}
		for n := range em.entities {
			if !names[n] {
				delete(em.entities, n)
			}
		}
	}
	for name := range e.models {
		if !live[name] {
			delete(e.models, name)
		}
	}
	e.mu.Unlock()

	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			j.status = e.runSignal(ctx, j.signal)
		}()
	}
	wg.Wait()
	// Canceled (the instance is being replaced): the queries' errors are no results, so nothing is settled or stored
	if ctx.Err() != nil {
		return
	}

	e.mu.Lock()
	for _, j := range jobs {
		if es := e.models[j.model.Model.Name].signals[j.key]; es != nil {
			es.status, es.ran = j.status, true
			es.next = now.Add(e.refreshOfLocked(j.signal))
		}
	}
	e.mu.Unlock()
	e.readExternal(ctx, loaded, now)
	// A nested model settles before the models that nest it
	for _, m := range format.NestedFirst(loaded) {
		e.settle(ctx, m, now)
	}
	e.flush(ctx)
	e.saveStates(ctx, loaded, now)
	e.markSeen(ctx, loaded, now)
	e.mu.Lock()
	e.lastStep = now
	e.mu.Unlock()
}
