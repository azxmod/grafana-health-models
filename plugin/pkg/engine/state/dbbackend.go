package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
)

func errUnknownKind(kind string) error {
	return fmt.Errorf("state: no table for documents of kind %q", kind)
}

// maxKeyLen is the longest document key, in characters: the MySQL column's size, held on every engine.
const maxKeyLen = 600

// queryTimeout bounds one read or write of the state.
const queryTimeout = 30 * time.Second

// dbBackend keeps the documents in the tables of the plugin's database, one per kind (pkg/engine/state/kinds). All
// documents are in memory (Load reads the tables again); every write is one transaction that checks each revision in
// SQL, raises the generation of each kind it wrote (hm_state_gen; a document's revision is the generation its write
// took, so it never repeats) and changes memory only once it has committed.
//
// ver counts, per kind, the times its documents changed in memory (a load, a refresh or a write of this instance); it
// is what the owners of decoded copies compare. gens are the generations the memory holds, as the table has them.
type dbBackend struct {
	get func() (*db.DB, error)

	// refreshing serializes Load and Refresh, which hold it across their reads; mu is never held across I/O
	refreshing sync.Mutex

	mu   sync.Mutex
	docs docSet
	gens map[string]int64
	ver  map[string]uint64
	// loaded: a Load has worked, so gens say what memory holds
	loaded bool
}

func newDBBackend(get func() (*db.DB, error)) *dbBackend {
	return &dbBackend{get: get, docs: docSet{}, gens: map[string]int64{}, ver: map[string]uint64{}}
}

// Load reads every kind again. A failed read leaves memory as it was (a holder's own writes are in it): the store
// refuses writes until one works.
func (b *dbBackend) Load() (Report, error) {
	b.refreshing.Lock()
	defer b.refreshing.Unlock()
	return b.loadAll()
}

// loadAll is Load (b.refreshing held).
func (b *dbBackend) loadAll() (Report, error) {
	start := time.Now()
	d, err := b.get()
	if err != nil {
		return Report{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	// The generations first: a write that commits meanwhile is read in full and counted again by the next refresh
	stored, err := readGens(ctx, d)
	if err != nil {
		return Report{}, err
	}
	gens := map[string]int64{}
	fresh := docSet{}
	for _, k := range kinds.All {
		gens[k.Name] = stored[k.Name] // every kind explicitly: a kind without a row is 0, and known
		m, err := readTable(ctx, d, k)
		if err != nil {
			return Report{}, err
		}
		if len(m) > 0 {
			fresh[k.Name] = m
		}
	}
	b.mu.Lock()
	b.docs, b.gens, b.loaded = fresh, gens, true
	for _, k := range kinds.All {
		b.ver[k.Name]++
	}
	b.mu.Unlock()
	return Report{Counts: fresh.counts(), Took: time.Since(start)}, nil
}

// Refresh reads the kinds whose generation moved since memory was read: one small query when nothing did. Until a
// Load has worked (the database was still opening) it reads everything; a kind memory has no generation for counts as
// moved.
func (b *dbBackend) Refresh() error {
	b.refreshing.Lock()
	defer b.refreshing.Unlock()
	b.mu.Lock()
	loaded := b.loaded
	b.mu.Unlock()
	if !loaded {
		_, err := b.loadAll()
		return err
	}
	d, err := b.get()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	gens, err := readGens(ctx, d)
	if err != nil {
		return err
	}
	for _, k := range kinds.All {
		b.mu.Lock()
		have, known := b.gens[k.Name]
		b.mu.Unlock()
		if known && have == gens[k.Name] {
			continue
		}
		m, err := readTable(ctx, d, k)
		if err != nil {
			return err
		}
		b.mu.Lock()
		b.docs[k.Name] = m
		b.gens[k.Name] = gens[k.Name]
		b.ver[k.Name]++
		b.mu.Unlock()
	}
	return nil
}

// Version is how many times the kind's documents changed in memory.
func (b *dbBackend) Version(kind string) uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ver[kind]
}

// Read is one document as the database has it now.
func (b *dbBackend) Read(kind, key string) (Doc, bool, error) {
	d, err := b.get()
	if err != nil {
		return Doc{}, false, err
	}
	t, ok := kinds.Lookup(kind)
	if !ok {
		return Doc{}, false, errUnknownKind(kind)
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	var rev int64
	var data string
	err = d.SQL().QueryRowContext(ctx, d.Engine().Bind("SELECT rev, data FROM "+t.Table+" WHERE "+t.Key+" = ?"), key).Scan(&rev, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return Doc{}, false, nil
	}
	if err != nil {
		return Doc{}, false, fmt.Errorf("reading the state from the database: %w", err)
	}
	return Doc{Key: key, Rev: rev, Data: json.RawMessage(data)}, true, nil
}

func (b *dbBackend) Get(kind, key string) (Doc, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.docs.get(kind, key)
}

func (b *dbBackend) List(kind string) []Doc {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.docs.list(kind)
}

// Apply writes the operations in one transaction. A holder (the lease's owner) is checked in it, on the lease row
// locked until the commit, so a takeover can't slip in between the check and the write: ErrNotHolder.
func (b *dbBackend) Apply(ops []rawOp, holder string) ([]int64, error) {
	for _, op := range ops {
		if _, ok := kinds.Lookup(op.Kind); !ok {
			return nil, errUnknownKind(op.Kind)
		}
		if utf8.RuneCountInString(op.Key) > maxKeyLen {
			return nil, fmt.Errorf("state: a document's key is up to %d characters", maxKeyLen)
		}
	}
	d, err := b.get()
	if err != nil {
		return nil, err
	}
	e := d.Engine()
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	tx, err := d.SQL().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if holder != "" {
		var h string
		err := tx.QueryRowContext(ctx, e.Bind("SELECT holder FROM hm_lease WHERE name = ? AND holder = ?"+e.Locking()), leaseName, holder).Scan(&h)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotHolder
		}
		if err != nil {
			return nil, fmt.Errorf("reading the state's lock before writing: %w", err)
		}
	}
	// Each write takes the next number of its kind's generation as its revision, so a revision is never used twice in
	// a kind, even by a document deleted and made again. The generations are raised first, by what the kind writes: a
	// replica reloads the kinds whose number moved.
	writes := map[string]int{}
	for _, op := range ops {
		writes[op.Kind]++
	}
	newGens := map[string]int64{}
	taken := map[string]int64{}
	for _, kind := range slices.Sorted(maps.Keys(writes)) {
		g, err := bumpGen(ctx, tx, e, kind, writes[kind])
		if err != nil {
			return nil, err
		}
		newGens[kind], taken[kind] = g, g-int64(writes[kind])
	}
	now := time.Now().UnixMicro()
	revs := make([]int64, len(ops))
	changed := map[[2]string]*Doc{}
	for i, op := range ops {
		t, _ := kinds.Lookup(op.Kind)
		taken[op.Kind]++
		var stored int64
		err := tx.QueryRowContext(ctx, e.Bind("SELECT rev FROM "+t.Table+" WHERE "+t.Key+" = ?"+e.Locking()), op.Key).Scan(&stored)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if op.Rev != Any && op.Rev != stored {
			return nil, &ConflictError{Kind: op.Kind, Key: op.Key, Have: op.Rev, Stored: stored}
		}
		id := [2]string{op.Kind, op.Key}
		if op.Data == nil {
			if stored != 0 {
				if _, err := tx.ExecContext(ctx, e.Bind("DELETE FROM "+t.Table+" WHERE "+t.Key+" = ?"), op.Key); err != nil {
					return nil, err
				}
			}
			changed[id] = nil
			continue
		}
		next := taken[op.Kind]
		var n int64
		if stored == 0 {
			res, err := tx.ExecContext(ctx, e.InsertIgnore(t.Table, t.Key, "rev", "data", "changed_at"), op.Key, next, string(op.Data), now)
			if err != nil {
				return nil, err
			}
			n, _ = res.RowsAffected()
		} else {
			res, err := tx.ExecContext(ctx, e.Bind("UPDATE "+t.Table+" SET rev = ?, data = ?, changed_at = ? WHERE "+t.Key+" = ? AND rev = ?"),
				next, string(op.Data), now, op.Key, stored)
			if err != nil {
				return nil, err
			}
			n, _ = res.RowsAffected()
		}
		if n != 1 {
			// Someone wrote between the read and the write (without the lease, or the lock a row's read takes isn't there)
			return nil, &ConflictError{Kind: op.Kind, Key: op.Key, Have: op.Rev, Stored: stored}
		}
		revs[i] = next
		changed[id] = &Doc{Key: op.Key, Rev: next, Data: op.Data}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.docs.apply(changed)
	for kind, g := range newGens {
		b.gens[kind] = g
		b.ver[kind]++
	}
	b.mu.Unlock()
	return revs, nil
}
