package evaluator

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

type evalModel struct {
	signals  map[string]*evalSignal // "entity/signal"
	entities map[string]*evalEntity
	ready    bool // every signal has a result
	// nested is each nesting entity's nested model's state, as its nested signal: set by the roll-up
	nested map[string]healthmodels.SignalStatus
	// nestedRefs are the models of other sources the nesting entities stand for, by entity
	nestedRefs map[string]healthmodels.Nesting
	// gapChecked: when the model was last evaluated has been read since the start
	gapChecked bool
	// seenAt is when the store was last told the model was evaluated
	seenAt time.Time
	// savedStates and savedAt are what the states were when they were last saved (saveStates), and when
	savedStates map[string]custom.EntityStatus
	savedAt     time.Time
	// loadErr is why the previous states can't be read from the store, while that fails: not ready for a reason that
	// doesn't go away by waiting
	loadErr string
}

type evalSignal struct {
	status healthmodels.SignalStatus
	ran    bool
	next   time.Time
	loaded bool // previous state read from the store
	stored string
	// def identifies the signal's definition: a change runs it again at once
	def string
}

type evalEntity struct {
	state   string
	changed time.Time
	loaded  bool
	// resumeState and resumeAt are the state the entity had before a stop and since when: when it comes back in that
	// state, the stretch it wasn't evaluated doesn't start a new alert (changed is the old one)
	resumeState string
	resumeAt    time.Time
}

// Reduce is the value of a series by the reducer ("" is last); NaN and infinite points are skipped. ok is false
// without a usable point.
func Reduce(reducer string, values []float64) (float64, bool) {
	var vs []float64
	for _, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			vs = append(vs, v)
		}
	}
	if len(vs) == 0 {
		return 0, false
	}
	switch reducer {
	case "mean", "sum":
		sum := 0.0
		for _, v := range vs {
			sum += v
		}
		if reducer == "mean" {
			return sum / float64(len(vs)), true
		}
		return sum, true
	case "min":
		m := vs[0]
		for _, v := range vs {
			m = min(m, v)
		}
		return m, true
	case "max":
		m := vs[0]
		for _, v := range vs {
			m = max(m, v)
		}
		return m, true
	}
	return vs[len(vs)-1], true
}

// settle rolls the model's states up once every signal has a result, and records what changed since the last time
// (or since the store's last change, after a restart). The model is ready only at the end, when every signal's and
// entity's previous state is loaded (a store that can't be read leaves it not ready, tried again next step: a guess
// would record a false change and a new alert) and every entity has its state. Every change of the step has the
// step's time, so an entity's change never sorts before its cause.
func (e *Evaluator) settle(ctx context.Context, m *format.Model, now time.Time) {
	name := m.Model.Name
	e.mu.Lock()
	em := e.models[name]
	if em == nil {
		e.mu.Unlock()
		return
	}
	ran := true
	for _, s := range em.signals {
		ran = ran && s.ran
	}
	// A nested model that is loaded but has no states yet: wait, so the entity doesn't flip through Unknown
	for _, ent := range m.Entities {
		if nm, _, ok := m.Nested(ent.Name); ok && e.models[nm] != nil && !e.models[nm].ready {
			ran = false
		}
		// A model of another source not read yet (after a start): wait for the read, so the entity isn't written Unknown
		if n, ok := m.External(ent.Name); ok {
			if _, read := e.external[n]; !read {
				ran = false
			}
		}
	}
	var needSignals, needEntities []string
	for k, s := range em.signals {
		if !s.loaded {
			needSignals = append(needSignals, k)
		}
	}
	for _, ent := range m.Entities {
		if ee := em.entities[ent.Name]; ee == nil || !ee.loaded {
			needEntities = append(needEntities, ent.Name)
		}
	}
	if !ran || len(needSignals)+len(needEntities) > 0 {
		em.ready = false
	}
	e.mu.Unlock()
	if !ran {
		return
	}

	// When the model was last evaluated before this start: a longer gap is time it was not evaluated
	var gapAt time.Time
	var gap bool
	if !em.gapChecked {
		at, ok, err := e.store.Evaluated(ctx, name)
		if err != nil {
			slog.Warn("Reading when a custom health model was last evaluated failed; trying again", "model", name, "error", err)
			e.setLoadErr(em, err)
			return
		}
		gapAt, gap = at, ok && now.Sub(at) > resumeGap
	}

	// Previous states after a restart, read outside the lock
	type last struct {
		state string
		at    time.Time
		ok    bool
	}
	lasts := map[string]last{}
	for _, k := range needSignals {
		ent, sig, _ := strings.Cut(k, "/")
		c, ok, err := e.store.Last(ctx, name, ent, sig, now)
		if err != nil {
			slog.Warn("Reading a custom health model's last state failed; trying again", "model", name, "entity", ent, "signal", sig, "error", err)
			e.setLoadErr(em, err)
			return
		}
		lasts[k] = last{c.State, c.Time, ok}
	}
	for _, n := range needEntities {
		c, ok, err := e.store.Last(ctx, name, n, "", now)
		if err != nil {
			slog.Warn("Reading a custom health model's last state failed; trying again", "model", name, "entity", n, "error", err)
			e.setLoadErr(em, err)
			return
		}
		lasts[n] = last{c.State, c.Time, ok}
	}

	var changes []Change
	before := map[string]last{} // what the entities were before the stop
	if gap {
		// Not evaluated from the last evaluation until now: Unknown from then on, so the new states follow from Unknown
		for _, k := range append(append([]string(nil), needSignals...), needEntities...) {
			l := lasts[k]
			if !l.ok || l.state == "Unknown" {
				continue
			}
			// A change within the last seconds before the stop is stored after the mark: the Unknown comes just after it
			at := gapAt
			if !l.at.Before(gapAt) {
				at = l.at.Add(time.Microsecond)
			}
			before[k] = l
			c := Change{Time: at, Model: name, Entity: k, Previous: l.state, State: "Unknown", Reason: notEvaluated}
			if ent, sig, isSignal := strings.Cut(k, "/"); isSignal {
				c.Entity, c.Signal = ent, sig
			}
			changes = append(changes, c)
			lasts[k] = last{"Unknown", at, true}
		}
	}
	e.mu.Lock()
	em.gapChecked = true
	for _, k := range needSignals {
		if s := em.signals[k]; s != nil {
			s.loaded, s.stored = true, "Unknown"
			if l := lasts[k]; l.ok {
				s.stored = l.state
			}
		}
	}
	for k, s := range em.signals {
		if s.status.HealthState != s.stored {
			ent, sig, _ := strings.Cut(k, "/")
			changes = append(changes, Change{Time: now, Model: name, Entity: ent, Signal: sig,
				Previous: s.stored, State: s.status.HealthState, Value: s.status.Value, Reason: s.status.Error})
			s.stored = s.status.HealthState
		}
	}
	states := e.rollUpLocked(m, em)
	for _, ent := range m.Entities {
		ee := em.entities[ent.Name]
		if ee == nil {
			ee = &evalEntity{}
			em.entities[ent.Name] = ee
		}
		state := states[ent.Name]
		if !ee.loaded {
			ee.loaded, ee.state = true, "Unknown"
			if l := lasts[ent.Name]; l.ok {
				ee.state, ee.changed = l.state, l.at
			}
			if b, ok := before[ent.Name]; ok {
				ee.resumeState, ee.resumeAt = b.state, b.at
			}
		}
		if state != ee.state {
			changes = append(changes, Change{Time: now, Model: name, Entity: ent.Name, Previous: ee.state, State: state,
				Reason: e.entityReasonLocked(m, ent, state, states, em)})
			ee.state, ee.changed = state, now
			if state == ee.resumeState {
				// Back in the state it was in before the stop: the same episode (its alert keeps its start)
				ee.changed = ee.resumeAt
			}
			ee.resumeState = ""
		} else if ee.changed.IsZero() {
			ee.changed = now
		}
	}
	em.ready, em.loadErr = true, ""
	e.pending = append(e.pending, changes...)
	if over := len(e.pending) - maxPending; over > 0 {
		e.pending = e.pending[over:]
	}
	e.mu.Unlock()
}

// rollUpLocked is every entity's state from the signals' states and the children's, children first.
func (e *Evaluator) rollUpLocked(m *format.Model, em *evalModel) map[string]string {
	children := map[string][]string{}
	for _, r := range m.Relationships {
		p := r.Properties
		children[p.ParentEntityName] = append(children[p.ParentEntityName], p.ChildEntityName)
	}
	byName := map[string]healthmodels.Entity{}
	for _, ent := range m.Entities {
		byName[ent.Name] = ent
	}
	rolled := map[string]string{}
	em.nested = map[string]healthmodels.SignalStatus{}
	em.nestedRefs = map[string]healthmodels.Nesting{}
	for _, ent := range m.Entities {
		if n, ok := m.External(ent.Name); ok {
			em.nestedRefs[ent.Name] = n
		}
	}
	var state func(name string) string
	state = func(name string) string {
		if s, ok := rolled[name]; ok {
			return s
		}
		rolled[name] = "Unknown" // guards a cycle (validated away on load)
		ent := byName[name]
		var own []string
		for _, s := range ent.Properties.SignalGroups.AllSignals() {
			if es := em.signals[name+"/"+s.Name]; es != nil {
				own = append(own, es.status.HealthState)
			}
		}
		if ns, ok := e.nestedStatusLocked(m, name); ok {
			em.nested[name] = ns
			own = append(own, ns.HealthState)
		}
		var kids []states.Child
		for _, c := range children[name] {
			kids = append(kids, states.Child{State: state(c), Impact: byName[c].Properties.Impact})
		}
		rolled[name] = states.EntityState(own, kids, ent.Properties.SignalGroups.Dependencies)
		return rolled[name]
	}
	for _, ent := range m.Entities {
		state(ent.Name)
	}
	return rolled
}

// nestedStatusLocked is the state of the model the entity nests, from the nested model's entity (its root unless the
// file names one), as the entity's nested signal. Unknown, with the reason, when that model or entity isn't there.
// ok is false for an entity that nests none.
func (e *Evaluator) nestedStatusLocked(m *format.Model, entity string) (healthmodels.SignalStatus, bool) {
	if n, ok := m.External(entity); ok {
		return e.externalStatusLocked(n), true
	}
	nm, ne, ok := m.Nested(entity)
	if !ok {
		return healthmodels.SignalStatus{}, false
	}
	ss := healthmodels.SignalStatus{HealthState: "Unknown", ReportedAt: e.now()}
	em := e.models[nm]
	switch {
	case em == nil:
		ss.Error = "the health model " + nm + " isn't there"
	case em.entities[ne] == nil:
		ss.Error = "the health model " + nm + " has no entity " + ne
	default:
		ss.HealthState = em.entities[ne].state
	}
	return ss, true
}

// entityReasonLocked names what put the entity in its state: its signals in that state, else the failing entity
// below it (the failing children; for a nesting entity the deepest failing entity it stands for, with the entities
// between: "Baskets, via Gateway"). Names only, no readings, so the label stays the same while the state does.
func (e *Evaluator) entityReasonLocked(m *format.Model, ent healthmodels.Entity, state string, rolled map[string]string, em *evalModel) string {
	if state == "Healthy" || state == "Unknown" {
		return ""
	}
	var parts []string
	for _, s := range ent.Properties.SignalGroups.AllSignals() {
		if es := em.signals[ent.Name+"/"+s.Name]; es != nil && es.status.HealthState == state {
			parts = append(parts, s.DisplayName)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, ", ")
	}
	if ns, ok := em.nested[ent.Name]; ok && ns.HealthState == state {
		if n, ok := m.External(ent.Name); ok {
			return cmpOr(n.Name, n.ModelID)
		}
		if nm, ne, ok := m.Nested(ent.Name); ok {
			if text := e.nestedCauseLocked(nm, ne); text != "" {
				return text
			}
		}
	}
	for _, r := range m.Relationships {
		if p := r.Properties; p.ParentEntityName == ent.Name && healthmodels.Failing(rolled[p.ChildEntityName]) {
			parts = append(parts, entityTitle(m, p.ChildEntityName))
		}
	}
	return strings.Join(parts, ", ")
}

// nestedCauseLocked is the deepest failing entity at or below entity of model name, following nesting entities into
// the models they stand for, then "via" the entities from entity down to it; "" when the model isn't loaded or
// nothing fails.
func (e *Evaluator) nestedCauseLocked(name, entity string) string {
	loaded := e.src.Loaded(context.Background())
	var via []string
	cur, last := entity, ""
	for depth := 0; depth < 50; depth++ {
		var m *format.Model
		for _, l := range loaded {
			if l.Model.Name == name {
				m = l
			}
		}
		em := e.models[name]
		if m == nil || em == nil {
			break
		}
		failing := func(n string) bool { ee := em.entities[n]; return ee != nil && healthmodels.Failing(ee.state) }
		// A nested model's root takes the place of the nesting entity: it is not named again
		start := cur
		for seen := 0; failing(cur) && seen < 50; seen++ {
			next := ""
			for _, r := range m.Relationships {
				if p := r.Properties; p.ParentEntityName == cur && failing(p.ChildEntityName) {
					next = p.ChildEntityName
					break
				}
			}
			if next == "" {
				break
			}
			if cur != name || cur != start {
				via = append(via, entityTitle(m, cur))
			}
			cur = next
		}
		if !failing(cur) {
			break
		}
		last = entityTitle(m, cur)
		nm, ne, ok := m.Nested(cur)
		if !ok {
			break
		}
		via = append(via, last)
		name, cur = nm, ne
	}
	if last == "" {
		return ""
	}
	if len(via) > 0 && via[len(via)-1] == last {
		via = via[:len(via)-1]
	}
	if len(via) == 0 {
		return last
	}
	return last + ", via " + strings.Join(via, " › ")
}

// entityTitle is the entity's display name, else its name.
func entityTitle(m *format.Model, name string) string {
	for _, ent := range m.Entities {
		if ent.Name == name {
			return cmp.Or(ent.Properties.DisplayName, name)
		}
	}
	return name
}

// setLoadErr records that the model's previous states can't be read from the store.
func (e *Evaluator) setLoadErr(em *evalModel, err error) {
	e.mu.Lock()
	em.loadErr = err.Error()
	e.mu.Unlock()
}
