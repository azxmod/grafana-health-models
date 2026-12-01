package state

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A lease that has been expired for longer than a whole ttl is nobody's but a crashed holder's: taken at once, not
// after another ttl of watching it stand still.
func TestALongExpiredLeaseIsTakenAtOnce(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	foreignLease(t, d, -2*leaseTTL)
	s := Open(Use(d))
	start := time.Now()
	run(t, s)
	if took := time.Since(start); took > leaseTTL/2 {
		t.Errorf("taken after %v; want at once", took)
	}
	s.Release()
}

// A state that can't be read when the lease is taken: the lock goes back at once instead of being held read-only and
// renewed, and the take is tried again until the state reads.
func TestAFailedReadAtTheTakeLetsTheLockGoAndRetries(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	if _, err := d.SQL().Exec("ALTER TABLE hm_cards RENAME TO hm_cards_away"); err != nil {
		t.Fatal(err)
	}
	restore := func() { _, _ = d.SQL().Exec("ALTER TABLE hm_cards_away RENAME TO hm_cards") }
	t.Cleanup(restore)
	s := Open(Use(d))
	taken := make(chan error, 1)
	go func() { taken <- s.Run(context.Background()) }()
	time.Sleep(4 * retryLock)
	if s.Holding() {
		t.Fatal("holding a state it can't read")
	}
	if h := leaseHolder(t, d); h != "" {
		t.Errorf("the lease is held by %q while the state can't be read", h)
	}
	restore()
	if err := <-taken; err != nil || !s.Holding() || s.ReadError() != "" {
		t.Fatalf("after the table is back: %v, holding %v, read error %q", err, s.Holding(), s.ReadError())
	}
	if _, err := s.Put(KindCard, "a", note{}, 0); err != nil {
		t.Error(err)
	}
	s.Release()
}

// failingApply makes a write that went through look failed (a commit whose answer was lost).
type failingApply struct {
	Backend
	lose func()
}

func (f failingApply) Apply([]rawOp, string) ([]int64, error) {
	f.lose()
	return nil, errors.New("connection reset by peer")
}

// A conflict, or a write whose commit is unclear, leaves the memory as the database has it, not behind it.
func TestAStoreReadsAgainAfterAConflictOrAnUnclearCommit(t *testing.T) {
	d := testDB(t)
	a, b := OpenUnlocked(Use(d)), OpenUnlocked(Use(d))
	rev, _ := a.Put(KindModel, "m", note{"0"}, 0)
	if _, err := b.Put(KindModel, "m", note{"1"}, Any); err != nil { // a's memory is behind
		t.Fatal(err)
	}
	if _, err := a.Put(KindModel, "m", note{"2"}, rev); !errors.Is(err, ErrConflict) {
		t.Fatalf("the stale save: %v", err)
	}
	if n, r, _ := get(t, a, KindModel, "m"); r != rev+1 || n.Text != "1" {
		t.Errorf("after the conflict a reads %v rev %d; want the database's", n, r)
	}
	// The server commits and the answer is lost
	inner := a.backend
	a.backend = failingApply{Backend: inner, lose: func() {
		if _, err := b.Put(KindModel, "m", note{"3"}, Any); err != nil {
			t.Error(err)
		}
	}}
	if _, err := a.Put(KindModel, "m", note{"x"}, Any); err == nil {
		t.Fatal("the failed commit reported success")
	}
	if n, r, _ := get(t, a, KindModel, "m"); r != rev+2 || n.Text != "3" {
		t.Errorf("after the failed commit a reads %v rev %d", n, r)
	}
	a.backend = inner
	if _, err := a.Put(KindModel, "m", note{"4"}, rev+2); err != nil {
		t.Errorf("the next save from what it read: %v", err)
	}
}

// A new app instance hands over every store of the process, whatever its database.
func TestHandOverReleasesEveryStoreOfTheProcess(t *testing.T) {
	a, b := Open(Use(testDB(t))), Open(Use(testDB(t)))
	run(t, a)
	run(t, b)
	HandOver()
	deadline := time.Now().Add(2 * time.Second)
	for (a.Holding() || b.Holding()) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if a.Holding() || b.Holding() {
		t.Errorf("still holding after the hand-over: %v %v", a.Holding(), b.Holding())
	}
}

// A store that doesn't hold the lock reads one document from the database for Get, and the table for List at most
// once per reloadEvery.
func TestANonHolderReadsFreshDocumentsAndThrottlesTheTable(t *testing.T) {
	d := testDB(t)
	writer := OpenUnlocked(Use(d))
	reader := Open(Use(d)) // never runs: doesn't hold
	if _, err := writer.Put(KindCard, "a", note{"1"}, 0); err != nil {
		t.Fatal(err)
	}
	if n, _, ok := get(t, reader, KindCard, "a"); !ok || n.Text != "1" {
		t.Errorf("Get reads %v", n)
	}
	saved := reloadEvery
	reloadEvery = time.Hour
	t.Cleanup(func() { reloadEvery = saved })
	reader.mu.Lock()
	reader.loaded = time.Now()
	reader.mu.Unlock()
	if _, err := writer.Put(KindCard, "b", note{"2"}, 0); err != nil {
		t.Fatal(err)
	}
	if got := len(reader.List(KindCard)); got != 0 {
		t.Errorf("List read the table again within reloadEvery: %d documents", got)
	}
	reloadEvery = 0
	if got := len(reader.List(KindCard)); got != 2 {
		t.Errorf("List after reloadEvery: %d documents, want 2", got)
	}
}
