package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
)

// Source is where a Store's documents live: the plugin's database, which may be still opening or not usable (DB says
// so with an error until it is open). There is no other place: without a database the store reads nothing and writes
// nothing (ReadError says why). Key names the database among the instances of the process: the ones with the same
// Key are the same state (a settings save makes a new instance).
type Source struct {
	Key string
	DB  func() (*db.DB, error)
}

// Use is the Source of an open database.
func Use(d *db.DB) Source {
	return Source{Key: fmt.Sprintf("%p", d), DB: func() (*db.DB, error) { return d, nil }}
}

// ErrNotHolder is a write by an instance that doesn't hold the lock (yet, or any more).
var ErrNotHolder = errors.New("this instance of the plugin doesn't hold the state's lock; another one is the active writer")

// ErrReadOnly is a write to a state the store can't use: the database isn't open or can't be read. Nothing is written.
var ErrReadOnly = errors.New("the state can't be read: nothing is written to it")

// Store is one app instance's view of the state: the documents (by kind and key) in its backend, written only while it
// holds the lock.
type Store struct {
	// key names the source among the instances of the process
	key string
	// backend keeps the documents (the database)
	backend Backend
	// noLock: the store writes without taking the lock (OpenUnlocked)
	noLock bool
	// lease is the lock of the store (dblease.go)
	lease leaser

	mu      sync.Mutex
	holding bool
	closing bool
	unlock  func()
	work    sync.WaitGroup
	ready   chan struct{}
	// lapsed is closed when the store loses the lock it took; a take makes a new one
	lapsed chan struct{}
	stop   chan struct{} // ends the lease's renewals
	// done is closed when Release has let the lock go
	done chan struct{}
	// loaded is when the table was last read in full (a non-holder's reads are throttled by it)
	loaded time.Time
	hooks  []func()
	// readErr is why the state can't be read (the database isn't open, a failed read): nothing is written until a
	// read succeeds, which taking the lock does
	readErr string
	// lost says why the store stopped holding the lock while it ran (another instance took the lease over); it waits to
	// take it back, and the field is cleared when it does
	lost string
	// warned: a write skipped for an unreadable state was logged
	warned bool
}

// Open is the store of the state in src, read now. It doesn't hold the lock until Run takes it.
func Open(src Source) *Store {
	s := &Store{key: src.Key, ready: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	s.backend = newDBBackend(src.DB)
	s.lease = newDBLease(src.DB)
	s.mu.Lock()
	s.loadLocked(true)
	s.mu.Unlock()
	return s
}

// OpenUnlocked is a store that holds without taking the lock, for tests and tools: the state in src.
func OpenUnlocked(src Source) *Store {
	s := &Store{key: src.Key, ready: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{}), noLock: true, holding: true}
	s.backend = newDBBackend(src.DB)
	s.mu.Lock()
	s.loadLocked(true)
	s.mu.Unlock()
	close(s.ready)
	return s
}

// OnAcquire adds a function run each time the store takes the lock, after the state is read again and before Ready:
// what its owner keeps in memory is read again, and what was pending when the last holder stopped is handled.
func (s *Store) OnAcquire(f func()) {
	s.mu.Lock()
	s.hooks = append(s.hooks, f)
	s.mu.Unlock()
}

// reloadEvery is how often an instance that doesn't hold the lock looks for changes in the table (Refresh).
var reloadEvery = time.Second

// loadLocked reads the whole state again (s.mu held), and says how long it took when announce is set. A state that
// can't be read is held as it was (empty at the start) and never written (ReadError); the next take, or write, reads it again.
func (s *Store) loadLocked(announce bool) {
	s.readErr = ""
	s.loaded = time.Now()
	rep, err := s.backend.Load()
	if err != nil {
		s.readErr = err.Error()
		if announce {
			slog.Warn("The plugin's state can't be read yet; nothing is read or written until it can be", "error", err)
		}
		return
	}
	if announce {
		var parts []any
		for _, k := range kinds.Names() {
			parts = append(parts, k, rep.Counts[k])
		}
		slog.Info("Read the plugin's state", append([]any{"took", rep.Took.Round(time.Microsecond).String()}, parts...)...)
	}
}

// docReader is a backend that can read one document from where it lives, past its memory.
type docReader interface {
	Read(kind, key string) (Doc, bool, error)
}

// Get reads a document into v; ok is false when there is none. rev is its revision. An instance that doesn't hold the
// lock reads the document from the database: the holder may have written it.
func (s *Store) Get(kind, key string, v any) (rev int64, ok bool, err error) {
	s.mu.Lock()
	holding := s.holding
	s.mu.Unlock()
	var d Doc
	if r, can := s.backend.(docReader); can && !holding {
		if d, ok, err = r.Read(kind, key); err != nil {
			return 0, false, err
		}
		if !ok {
			return 0, false, nil
		}
		return d.Rev, true, d.Decode(v)
	}
	d, ok = s.backend.Get(kind, key)
	if !ok {
		return 0, false, nil
	}
	return d.Rev, true, d.Decode(v)
}

// List are the documents of a kind in key order. An instance that doesn't hold the lock looks for changes first
// (Refresh).
func (s *Store) List(kind string) []Doc {
	s.Refresh()
	return s.backend.List(kind)
}

// Cached is List without the look for changes: the documents as memory holds them, no database read. For owners that
// decode under a mutex of their own, after the caller's Refresh.
func (s *Store) Cached(kind string) []Doc { return s.backend.List(kind) }

// SetReloadEvery sets how often an instance that doesn't hold the lock looks for changes (0: at every call), for
// tests; restore puts the old interval back.
func SetReloadEvery(d time.Duration) (restore func()) {
	saved := reloadEvery
	reloadEvery = d
	return func() { reloadEvery = saved }
}

// Refresh brings the memory of an instance that doesn't hold the lock up to date: it reads the generation of each kind
// (hm_state_gen) and reads again only the kinds that moved, at most once per reloadEvery. The holder's memory is
// the state, so it does nothing. The store's mutex is not held while the database is read.
func (s *Store) Refresh() {
	s.mu.Lock()
	if s.holding || time.Since(s.loaded) < reloadEvery {
		s.mu.Unlock()
		return
	}
	s.loaded = time.Now()
	s.mu.Unlock()
	err := s.backend.Refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.holding {
		return // took the lock meanwhile: its own read decides
	}
	s.readErr = ""
	if err != nil {
		s.readErr = err.Error()
	}
}

// Version is how many times the documents of the kind changed in memory (read again, or written by this instance): a
// number that differs from the one an owner kept means its decoded copy is behind. It reads nothing; call Refresh
// first.
func (s *Store) Version(kind string) uint64 { return s.backend.Version(kind) }

// Put stores the document, which must be at revision rev (0: not there yet; Any: whatever it is). It returns the new
// revision, or ErrConflict (a *ConflictError) when the stored one differs.
func (s *Store) Put(kind, key string, v any, rev int64) (int64, error) {
	revs, err := s.apply([]Op{{Kind: kind, Key: key, Rev: rev, Value: v}})
	if err != nil {
		return 0, err
	}
	return revs[0], nil
}

// Delete removes the document, which must be at revision rev (Any: whatever it is); a missing one is not an error
// when rev is Any.
func (s *Store) Delete(kind, key string, rev int64) error {
	_, err := s.apply([]Op{{Kind: kind, Key: key, Rev: rev, Delete: true}})
	return err
}

// Batch applies the operations together, in one transaction: every revision is checked and none is written when one
// differs (ErrConflict).
func (s *Store) Batch(ops ...Op) error {
	_, err := s.apply(ops)
	return err
}

// Write is Batch that also returns the revision each operation made (0 for a delete), in the order of ops.
func (s *Store) Write(ops ...Op) ([]int64, error) { return s.apply(ops) }

// apply is the one way in: only the holder writes (ErrNotHolder), and the database checks its lease in the write's
// transaction (the fence): a store that lost it stops. A state that can't be read is read again first, and never
// written while it can't be (ErrReadOnly).
func (s *Store) apply(ops []Op) ([]int64, error) {
	raw := make([]rawOp, 0, len(ops))
	for _, op := range ops {
		r := rawOp{Kind: op.Kind, Key: op.Key, Rev: op.Rev}
		if !op.Delete {
			b, err := json.Marshal(op.Value)
			if err != nil {
				return nil, err
			}
			r.Data = b
		}
		raw = append(raw, r)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.holding {
		return nil, ErrNotHolder
	}
	if s.readErr != "" {
		s.loadLocked(false)
	}
	if s.readErr != "" {
		if !s.warned {
			slog.Error("The plugin's state can't be read; nothing is written to it", "error", s.readErr)
			s.warned = true
		}
		return nil, ErrReadOnly
	}
	holder := ""
	if !s.noLock {
		holder = s.lease.id()
	}
	revs, err := s.backend.Apply(raw, holder)
	switch {
	case errors.Is(err, ErrNotHolder):
		s.loseLocked("the state's lock names another instance (taken over, or removed)")
	case err != nil:
		// A conflict means memory is behind the database, and a failed commit may have gone through: read it again
		s.loadLocked(false)
	}
	return revs, err
}

// ReadError is why the state can't be used (no database, one still opening, a failed read): the store then writes
// nothing and keeps the last state it read; "" when it could be read.
func (s *Store) ReadError() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readErr
}

// Lost is why the store stopped holding the lock while it ran (another instance took the lease over) and has not
// taken it back yet; "" when it holds, or never did.
func (s *Store) Lost() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lost
}
