package operations

import (
	"errors"
	"maps"
	"sync"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// ErrNothingChanged is what a change function returns when it found nothing to change: Change writes nothing and
// returns it, which the caller takes as done.
var ErrNothingChanged = errors.New("nothing changed")

// Store keeps the operations in the state (pkg/engine/state): a document per model, per team and per
// catalog, each with its revision. The operations are read whole at start and each time this instance takes the
// lock; a change writes only the documents it changed, in one Batch.
type Store struct {
	st *state.Store
	// key seals the teams' Workflow links (nil: none)
	key seal.Key
	// EmailChannel says the plugin can send email (Ops.emailChannel); set once at start
	EmailChannel bool
	// MembersReach is Ops.membersReach; set once at start (the team resources' cached read of the members)
	MembersReach func(team string) bool

	// warned are the teams whose unreadable Workflow link was logged
	warned sync.Map

	mu  sync.Mutex
	cur Ops
	// ver is the state's version of each kind when its documents were last decoded into cur: a replica decodes again
	// only the kinds that moved
	ver map[string]uint64
}

func New(st *state.Store, key seal.Key) *Store {
	o := &Store{st: st, key: key, ver: map[string]uint64{}}
	o.load()
	st.OnAcquire(o.load)
	return o
}

// Revs are the revisions of the documents in the operations, by kind and key.
type Revs map[string]map[string]int64

func (r Revs) clone() Revs {
	out := Revs{}
	for k, m := range r {
		out[k] = maps.Clone(m)
	}
	return out
}

func (o *Store) load() {
	o.mu.Lock()
	o.loadLocked(opsKinds)
	o.mu.Unlock()
	o.sealLinks()
}

// refresh brings a replica's copy up to date: the state looks for the kinds that changed (it reads no more than one
// small table when nothing did), and only those are decoded again. The holder's copy is the state, so it does nothing.
func (o *Store) refresh() {
	if o.st.Holding() {
		return
	}
	o.st.Refresh() // reads the database, so before the lock
	o.mu.Lock()
	defer o.mu.Unlock()
	o.reloadMovedLocked()
}

// reloadMovedLocked decodes again the kinds whose documents changed in the state since they were last decoded (o.mu held).
func (o *Store) reloadMovedLocked() {
	var moved []opsKind
	for _, k := range opsKinds {
		if o.st.Version(k.name()) != o.ver[k.name()] {
			moved = append(moved, k)
		}
	}
	if len(moved) > 0 {
		o.loadLocked(moved)
	}
}

// loadLocked reads the documents of the kinds into cur (o.mu held; the other kinds stay as they are), and repairs
// what a stop between the writes of one action left: a subscription of a team that has no document (the team's
// document is the last thing a team's removal writes).
func (o *Store) loadLocked(kinds []opsKind) {
	ops := o.cur
	ops.revs = maps.Clone(o.cur.revs) // the kinds' own maps are replaced below, never changed
	if ops.revs == nil {
		ops.revs = Revs{}
	}
	for _, k := range kinds {
		o.ver[k.name()] = o.st.Version(k.name())
		k.read(&ops, o.st.Cached(k.name()))
	}
	o.cur = ops
	if !o.st.Holding() {
		return
	}
	repaired := o.cur
	repaired.Models = maps.Clone(o.cur.Models)
	changed := false
	for key, m := range repaired.Models {
		for _, team := range m.SubscribedTeams() {
			if _, ok := ops.Teams[team]; !ok {
				m.Model, _ = m.Model.WithoutTeam(team)
				if len(m.Subscriptions) == 0 {
					m.Subscriptions = nil
				}
				log.DefaultLogger.Warn("Dropped the subscription of a team that has no settings document (a removal that stopped half way)", "model", key, "team", team)
				repaired.Models[key], changed = m, true
			}
		}
	}
	if changed {
		if err := o.write(o.cur, repaired); err != nil {
			log.DefaultLogger.Warn("Saving the repaired subscriptions failed", "error", err)
		}
	}
}

// sealLinks seals the teams' Workflow links stored plain, in one write, once this instance holds the state and
// has a key.
func (o *Store) sealLinks() {
	if len(o.key) == 0 || !o.st.Holding() {
		return
	}
	plain := false
	o.mu.Lock()
	for _, t := range o.cur.Teams {
		plain = plain || (t.Workflow != "" && !seal.IsSealed(t.Workflow))
	}
	o.mu.Unlock()
	if !plain {
		return
	}
	_, err := o.Change(func(cur Ops) (Ops, error) {
		for id, t := range cur.Teams {
			if t.Workflow == "" || seal.IsSealed(t.Workflow) {
				continue
			}
			v, err := o.key.Seal(t.Workflow, LinkAAD(id))
			if err != nil {
				return cur, err
			}
			t.Workflow = v
			cur.Teams[id] = t
		}
		return cur, nil
	})
	if err != nil {
		log.DefaultLogger.Warn("Sealing the teams' Workflow links failed; they stay as they are until the next load", "error", err)
		return
	}
	log.DefaultLogger.Info("The teams' Workflow links in the state are now encrypted")
}

// warnUnreadable logs once per team that its Workflow link can't be opened.
func (o *Store) warnUnreadable(team string) {
	if _, seen := o.warned.LoadOrStore(team, true); !seen {
		log.DefaultLogger.Warn("A team's Workflow link can't be opened with the state encryption key, so the team doesn't get cards through it: enter the link again in the team's settings", "team", team)
	}
}

// Get is the operations now: read again from the state while another instance holds it.
func (o *Store) Get() Ops {
	o.refresh()
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.withKey(o.cur)
}

// Begin starts work that may write outside the operations' lock (a call to Grafana that only the holder makes): it fails
// with state.ErrNotHolder while this instance doesn't hold the state, and the lock is not let go until done is called.
func (o *Store) Begin() (done func(), err error) { return o.st.Begin() }

// withKey gives the operations the key that opens the Workflow links.
func (o *Store) withKey(ops Ops) Ops {
	ops.key, ops.unreadable, ops.emailChannel, ops.membersReach = o.key, o.warnUnreadable, o.EmailChannel, o.MembersReach
	return ops
}

// Change saves what fn makes of the operations now, read and written under one lock, so a team's save and an
// Admin's save of the rest don't undo each other. fn gets a copy it may change (its Teams, Models and Catalogs
// too); only the documents it changed are written. An error of fn's, such as a stale revision it found, writes
// nothing.
func (o *Store) Change(fn func(cur Ops) (Ops, error)) (Ops, error) {
	// Another instance writes: what this one holds may be older than its documents
	o.refresh()
	o.mu.Lock()
	defer o.mu.Unlock()
	cur := o.withKey(o.cur)
	for _, k := range opsKinds {
		k.clone(&cur)
	}
	ops, err := fn(cur)
	if err != nil {
		return o.cur, err
	}
	err = o.write(o.cur, ops)
	if err != nil && !errors.Is(err, state.ErrNotHolder) && !errors.Is(err, state.ErrReadOnly) {
		// A conflict or a failed write: the state read the documents again; what changed is decoded again, the change is
		// not applied
		o.reloadMovedLocked()
	}
	if err != nil {
		return o.cur, err
	}
	return ops, nil
}

// write writes what differs between the operations as they are stored (prev) and next (o.mu held), in one Batch
// (diffOps for the order). The revisions follow when it is written.
func (o *Store) write(prev, next Ops) error {
	batch, bump := diffOps(prev, next)
	if len(batch) == 0 {
		return nil
	}
	made, err := o.st.Write(batch...)
	switch {
	case errors.Is(err, state.ErrNotHolder), errors.Is(err, state.ErrReadOnly):
		return err
	case errors.Is(err, state.ErrConflict):
		// Another writer changed a document this instance had: read it all again; the caller's change is not applied
		return err
	case err != nil:
		// Not saved (no volume, a full disk): the operations stay as they are, the save answers 500, and what some of
		// its files may have written is read again
		log.DefaultLogger.Warn("Writing the operations to the state failed; nothing is changed", "error", err)
		return err
	}
	revs := prev.revs.clone()
	bump(revs, made)
	next.revs = revs
	o.cur = next
	for _, k := range opsKinds {
		o.ver[k.name()] = o.st.Version(k.name())
	}
	return nil
}

// ChangeModel saves what fn makes of the model's settings (fn also gets the model's revision), with the other models'
// as they are.
func (o *Store) ChangeModel(id string, fn func(m Model, rev int64) (Model, error)) error {
	_, err := o.Change(func(cur Ops) (Ops, error) {
		m, err := fn(cur.ModelOf(id), cur.Rev(state.KindModel, ids.ModelKey(id)))
		if err != nil {
			return cur, err
		}
		if cur.Models == nil {
			cur.Models = map[string]Model{}
		}
		cur.Models[ids.ModelKey(id)] = m
		return cur, nil
	})
	return err
}
