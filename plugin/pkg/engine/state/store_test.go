package state

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

func run(t *testing.T, s *Store) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
}

type note struct {
	Text string `json:"text"`
}

func get(t *testing.T, s *Store, kind, key string) (note, int64, bool) {
	t.Helper()
	var n note
	rev, ok, err := s.Get(kind, key, &n)
	if err != nil {
		t.Fatal(err)
	}
	return n, rev, ok
}

// testDB is the database of a test: SQLite, or a server (integration_test.go).
var testDB = func(t testing.TB) *db.DB { return statetest.DB(t) }

// A backend is what the stores of a test share: a database. mk gives each test a fresh one.
type backendCase struct {
	name string
	mk   func(t *testing.T) Source
}

var backendCases = []backendCase{
	{"sqlite", func(t *testing.T) Source { return Use(testDB(t)) }},
}

// forEachBackend runs the test on every backend of backendCases.
func forEachBackend(t *testing.T, f func(t *testing.T, src Source)) {
	for _, c := range backendCases {
		t.Run(c.name, func(t *testing.T) { f(t, c.mk(t)) })
	}
}

func TestOneWriterTheOtherTakesOver(t *testing.T) {
	forEachBackend(t, func(t *testing.T, src Source) {
		first, second := Open(src), Open(src)
		run(t, first)
		if _, err := first.Put(KindCard, "a", note{"1"}, 0); err != nil {
			t.Fatal(err)
		}
		var reloads int
		second.OnAcquire(func() { reloads++ })
		took := make(chan error, 1)
		go func() { took <- second.Run(context.Background()) }()
		time.Sleep(3 * retryLock)
		if second.Holding() {
			t.Fatal("two instances hold the state")
		}
		if _, err := second.Put(KindCard, "b", note{}, 0); err != ErrNotHolder {
			t.Errorf("a write without the lock: %v", err)
		}
		// It reads what the holder wrote
		if n, _, ok := get(t, second, KindCard, "a"); !ok || n.Text != "1" {
			t.Errorf("the waiting instance reads %v", n)
		}
		// Work begun holds the release back; none begins after it
		done, err := first.Begin()
		if err != nil {
			t.Fatal(err)
		}
		released := make(chan struct{})
		go func() { first.Release(); close(released) }()
		time.Sleep(3 * retryLock)
		if second.Holding() {
			t.Fatal("taken over while the old instance's work ran")
		}
		if _, err := first.Begin(); err == nil {
			t.Error("work began while releasing")
		}
		_, _ = first.Put(KindCard, "a", note{"2"}, Any) // the work's last write
		done()
		<-released
		if err := <-took; err != nil || !second.Holding() || reloads != 1 {
			t.Fatalf("take over: %v, holding %v, reloads %d", err, second.Holding(), reloads)
		}
		if n, _, _ := get(t, second, KindCard, "a"); n.Text != "2" {
			t.Errorf("the new holder reads %v; want the old one's last write", n)
		}
		if _, err := first.Put(KindCard, "x", note{}, 0); err != ErrNotHolder {
			t.Errorf("the old instance wrote after it let go: %v", err)
		}
		second.Release()
	})
}

func TestEveryWriteRaisesTheRevision(t *testing.T) {
	forEachBackend(t, func(t *testing.T, src Source) {
		s := OpenUnlocked(src)
		r1, err := s.Put(KindModel, "custom/shop", note{"a"}, 0)
		if err != nil || r1 < 1 {
			t.Fatalf("first write: %d, %v", r1, err)
		}
		r2, err := s.Put(KindModel, "custom/shop", note{"b"}, r1)
		if err != nil || r2 <= r1 {
			t.Fatalf("second write: %d, %v", r2, err)
		}
		if _, err := s.Put(KindModel, "custom/shop", note{"c"}, 0); !errors.Is(err, ErrConflict) {
			t.Errorf("creating what exists: %v", err)
		}
		if _, err := s.Put(KindModel, "other", note{"c"}, 3); !errors.Is(err, ErrConflict) {
			t.Errorf("a revision of a document that isn't there: %v", err)
		}
		if err := s.Delete(KindModel, "custom/shop", r1); !errors.Is(err, ErrConflict) {
			t.Errorf("deleting a stale revision: %v", err)
		}
		r3, err := s.Put(KindModel, "custom/shop", note{"any"}, Any)
		if err != nil || r3 <= r2 {
			t.Errorf("a write that checks nothing: %d, %v", r3, err)
		}
		if err := s.Delete(KindModel, "custom/shop", Any); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := get(t, s, KindModel, "custom/shop"); ok {
			t.Error("still there")
		}
		if err := s.Delete(KindModel, "custom/shop", Any); err != nil {
			t.Errorf("deleting what isn't there, checking nothing: %v", err)
		}
		if r, err := s.Put(KindModel, "custom/shop", note{"again"}, Any); err != nil || r <= r3 {
			t.Errorf("a document written again after its delete goes on from %d: %d, %v", r3, r, err)
		}
	})
}

func TestSavesOfDifferentDocumentsBothLand(t *testing.T) {
	forEachBackend(t, func(t *testing.T, src Source) {
		s := OpenUnlocked(src)
		var wg sync.WaitGroup
		for _, key := range []string{"a", "b", "c", "d"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := s.Put(KindTeam, key, note{key}, 0); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if got := len(s.List(KindTeam)); got != 4 {
			t.Errorf("%d teams landed, want 4", got)
		}
	})
}

func TestTwoSavesFromOneRevisionOneConflicts(t *testing.T) {
	forEachBackend(t, func(t *testing.T, src Source) {
		s := OpenUnlocked(src)
		rev, _ := s.Put(KindModel, "m", note{"0"}, 0)
		var conflicts, saved int
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, text := range []string{"x", "y"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := s.Put(KindModel, "m", note{text}, rev)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					saved++
				case errors.Is(err, ErrConflict):
					conflicts++
				default:
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if saved != 1 || conflicts != 1 {
			t.Errorf("saved %d, conflicts %d; want one each", saved, conflicts)
		}
	})
}

// Two stores on one database, neither holding: the save of the one that read a document before the other's save
// conflicts in SQL, not in the first one's memory.
func TestASaveFromAnotherStoresStaleReadConflictsInTheDatabase(t *testing.T) {
	src := Use(testDB(t))
	a, b := OpenUnlocked(src), OpenUnlocked(src)
	rev, _ := a.Put(KindModel, "m", note{"0"}, 0)
	b.mu.Lock()
	b.loadLocked(false)
	b.mu.Unlock()
	if _, err := a.Put(KindModel, "m", note{"1"}, rev); err != nil {
		t.Fatal(err)
	}
	var ce *ConflictError
	if _, err := b.Put(KindModel, "m", note{"2"}, rev); !errors.As(err, &ce) || ce.Stored != rev+1 {
		t.Fatalf("the stale save: %v", err)
	}
}

func TestASaveAcrossAHandoverNeverLosesAWrite(t *testing.T) {
	forEachBackend(t, func(t *testing.T, src Source) {
		first, second := Open(src), Open(src)
		run(t, first)
		rev, _ := first.Put(KindModel, "m", note{"0"}, 0)
		// A page read the model at rev; the second instance takes over and a save lands there
		go first.Release()
		run(t, second)
		if _, err := second.Put(KindModel, "m", note{"theirs"}, rev); err != nil {
			t.Fatal(err)
		}
		// The page's save, with the revision it read, now meets a newer document; the old instance can't write at all
		if _, err := second.Put(KindModel, "m", note{"stale"}, rev); !errors.Is(err, ErrConflict) {
			t.Errorf("the stale save: %v", err)
		}
		if _, err := first.Put(KindModel, "m", note{"old holder"}, Any); !errors.Is(err, ErrNotHolder) {
			t.Errorf("the old holder: %v", err)
		}
		if n, _, _ := get(t, second, KindModel, "m"); n.Text != "theirs" {
			t.Errorf("the document is %q", n.Text)
		}
		second.Release()
	})
}

func TestABatchWithOneStaleRevisionWritesNothing(t *testing.T) {
	forEachBackend(t, func(t *testing.T, src Source) {
		s := OpenUnlocked(src)
		teamRev, _ := s.Put(KindTeam, "7", note{"t"}, 0)
		modelRev, _ := s.Put(KindModel, "m", note{"m"}, 0)
		// A model, a team and a card; the team's revision is stale
		err := s.Batch(
			Op{Kind: KindModel, Key: "m", Rev: modelRev, Value: note{"m2"}},
			Op{Kind: KindCard, Key: "c", Rev: 0, Value: note{"c"}},
			Op{Kind: KindTeam, Key: "7", Rev: teamRev + 5, Delete: true},
		)
		var ce *ConflictError
		if !errors.As(err, &ce) || ce.Kind != KindTeam || ce.Key != "7" || ce.Stored != teamRev {
			t.Fatalf("Batch = %v", err)
		}
		if n, rev, _ := get(t, s, KindModel, "m"); n.Text != "m" || rev != modelRev {
			t.Errorf("the model was written: %v rev %d", n, rev)
		}
		if _, _, ok := get(t, s, KindCard, "c"); ok {
			t.Error("the card was written")
		}
		if _, _, ok := get(t, s, KindTeam, "7"); !ok {
			t.Error("the team was deleted")
		}
		if src.DB != nil { // and in the database
			again := OpenUnlocked(src)
			if n, _, _ := get(t, again, KindModel, "m"); n.Text != "m" {
				t.Errorf("in the database: %v", n)
			}
			if _, _, ok := get(t, again, KindCard, "c"); ok {
				t.Error("the card is in the database")
			}
		}
		// With the right revisions all of it lands, the same operation twice on one document included
		err = s.Batch(
			Op{Kind: KindModel, Key: "m", Rev: modelRev, Value: note{"m2"}},
			Op{Kind: KindModel, Key: "m", Rev: modelRev + 1, Value: note{"m3"}},
			Op{Kind: KindCard, Key: "c", Rev: 0, Value: note{"c"}},
			Op{Kind: KindTeam, Key: "7", Rev: teamRev, Delete: true},
		)
		if err != nil {
			t.Fatal(err)
		}
		if n, rev, _ := get(t, s, KindModel, "m"); n.Text != "m3" || rev != modelRev+2 {
			t.Errorf("the model: %v rev %d", n, rev)
		}
		if _, _, ok := get(t, s, KindTeam, "7"); ok {
			t.Error("the team is still there")
		}
		if src.DB != nil {
			again := OpenUnlocked(src)
			if n, rev, _ := get(t, again, KindModel, "m"); n.Text != "m3" || rev != modelRev+2 {
				t.Errorf("the model in the database: %v rev %d", n, rev)
			}
		}
	})
}

func TestKeysWithSlashesAndLongKeysRoundTrip(t *testing.T) {
	src := Use(testDB(t))
	s := OpenUnlocked(src)
	keys := []string{"/Subscriptions/X/Providers/Y/shop", "custom/Online Shop", "7/teams", "ünï/ç∂de"}
	for _, k := range keys {
		if _, err := s.Put(KindModel, k, note{k}, 0); err != nil {
			t.Fatalf("%q: %v", k, err)
		}
	}
	again := OpenUnlocked(src)
	for _, k := range keys {
		if n, _, ok := get(t, again, KindModel, k); !ok || n.Text != k {
			t.Errorf("%q read back as %v", k, n)
		}
	}
	if got := len(again.List(KindModel)); got != len(keys) {
		t.Errorf("%d documents, want %d", got, len(keys))
	}
	long := make([]rune, maxKeyLen+1)
	for i := range long {
		long[i] = 'k'
	}
	if _, err := s.Put(KindModel, string(long), note{}, 0); err == nil {
		t.Error("a key past the column's size was stored")
	}
}

// Without a database the store reads nothing and writes nothing, and never keeps anything in memory.
func TestWithoutADatabaseNothingIsReadOrWritten(t *testing.T) {
	src := Source{Key: "none", DB: func() (*db.DB, error) { return nil, errors.New("no database configured") }}
	s := Open(src)
	if s.ReadError() != "no database configured" {
		t.Errorf("read error %q", s.ReadError())
	}
	if _, err := s.Put(KindCard, "a", note{"1"}, 0); err == nil {
		t.Error("a write without a database")
	}
	other := OpenUnlocked(src)
	if _, err := other.Put(KindCard, "a", note{"1"}, 0); !errors.Is(err, ErrReadOnly) {
		t.Errorf("an unlocked write without a database: %v", err)
	}
	if got := other.List(KindCard); len(got) != 0 {
		t.Errorf("read %d documents without a database", len(got))
	}
}

func TestTheStartUpReadCountsWhatItRead(t *testing.T) {
	d := testDB(t)
	s := OpenUnlocked(Use(d))
	for _, k := range []string{"a", "b", "c"} {
		_, _ = s.Put(KindModel, k, note{}, 0)
	}
	_, _ = s.Put(KindCard, "x", note{}, 0)
	rep, err := newDBBackend(Use(d).DB).Load()
	if err != nil || rep.Counts[KindModel] != 3 || rep.Counts[KindCard] != 1 || rep.Counts[KindTeam] != 0 {
		t.Errorf("report = %+v, %v", rep, err)
	}
}

// A database that isn't open yet: the store runs on defaults, writes answer ErrReadOnly with the reason, and taking
// the lock once it is open reads everything.
func TestADatabaseThatOpensLaterIsUsedOnceItDoes(t *testing.T) {
	d := testDB(t)
	var mu sync.Mutex
	open := false
	src := Source{Key: "late", DB: func() (*db.DB, error) {
		mu.Lock()
		defer mu.Unlock()
		if !open {
			return nil, errors.New("the database is still opening")
		}
		return d, nil
	}}
	seed := OpenUnlocked(Use(d))
	_, _ = seed.Put(KindTeam, "7", note{"before"}, 0)
	s := Open(src)
	if s.ReadError() == "" {
		t.Error("no reason while the database is closed")
	}
	if _, err := s.Put(KindTeam, "8", note{}, Any); !errors.Is(err, ErrReadOnly) && !errors.Is(err, ErrNotHolder) {
		t.Errorf("a write before the database is open: %v", err)
	}
	mu.Lock()
	open = true
	mu.Unlock()
	run(t, s)
	if s.ReadError() != "" {
		t.Errorf("read error %q after the take", s.ReadError())
	}
	if n, _, ok := get(t, s, KindTeam, "7"); !ok || n.Text != "before" {
		t.Errorf("reads %v", n)
	}
	if _, err := s.Put(KindTeam, "8", note{}, 0); err != nil {
		t.Errorf("a write after the database opened: %v", err)
	}
	s.Release()
}
