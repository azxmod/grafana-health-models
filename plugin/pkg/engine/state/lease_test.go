package state

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// shortLeases makes leases of 400 ms renewed every 100 ms for the stores the test opens.
func shortLeases(t *testing.T) {
	ttl, every := leaseTTL, renewEvery
	leaseTTL, renewEvery = 400*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { leaseTTL, renewEvery = ttl, every })
}

// putLease sets the lease row to holder, expiring in dur.
func putLease(d *db.DB, holder string, dur time.Duration) error {
	e := d.Engine()
	exp := time.Now().Add(dur).UnixMicro()
	res, err := d.SQL().Exec(e.Bind("UPDATE hm_lease SET holder = ?, expires_at = ? WHERE name = ?"), holder, exp, leaseName)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	_, err = d.SQL().Exec(e.InsertIgnore("hm_lease", "name", "holder", "expires_at"), leaseName, holder, exp)
	return err
}

// foreignLease is a lease of another instance, expiring in dur.
func foreignLease(t *testing.T, d *db.DB, dur time.Duration) {
	t.Helper()
	if err := putLease(d, "elsewhere", dur); err != nil {
		t.Fatal(err)
	}
}

func leaseHolder(t *testing.T, d *db.DB) string {
	t.Helper()
	var h string
	err := d.SQL().QueryRow(d.Engine().Bind("SELECT holder FROM hm_lease WHERE name = ?"), leaseName).Scan(&h)
	if err != nil {
		return ""
	}
	return h
}

func TestTheHolderRenewsAndTheOtherWaits(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	first, second := Open(Use(d)), Open(Use(d))
	run(t, first)
	go func() { _ = second.Run(context.Background()) }()
	time.Sleep(4 * leaseTTL)
	if second.Holding() || !first.Holding() {
		t.Fatalf("after several lease times: first %v, second %v; the renewed lease must hold", first.Holding(), second.Holding())
	}
	first.Release()
	deadline := time.Now().Add(2 * time.Second)
	for !second.Holding() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !second.Holding() {
		t.Fatal("not taken over after the release")
	}
	second.Release()
	if h := leaseHolder(t, d); h != "" {
		t.Errorf("the lease is still held by %q after its release", h)
	}
}

func TestACrashedHolderIsTakenOverOnceItsLeaseExpires(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	foreignLease(t, d, leaseTTL) // a holder elsewhere that stopped renewing
	s := Open(Use(d))
	start := time.Now()
	run(t, s)
	if took := time.Since(start); took < leaseTTL-50*time.Millisecond {
		t.Errorf("taken after %v, before the lease expired", took)
	}
	s.Release()
}

// The fence is in the write's transaction: a write by a holder whose lease row names another is refused, and nothing
// of it lands, a batch's first operations included.
func TestAWriteWithoutTheLeaseWritesNothing(t *testing.T) {
	d := testDB(t)
	s := Open(Use(d))
	run(t, s)
	if err := s.Batch(Op{Kind: KindCard, Key: "a", Value: note{}}, Op{Kind: KindCard, Key: "b", Value: note{}}); err != nil {
		t.Fatal(err)
	}
	if err := putLease(d, "elsewhere", time.Hour); err != nil {
		t.Fatal(err)
	}
	err := s.Batch(Op{Kind: KindCard, Key: "c", Value: note{}, Rev: Any}, Op{Kind: KindCard, Key: "a", Value: note{"x"}, Rev: Any})
	if !errors.Is(err, ErrNotHolder) {
		t.Fatalf("Batch = %v", err)
	}
	if got := OpenUnlocked(Use(d)).List(KindCard); len(got) != 2 {
		t.Errorf("%d cards in the database, want the 2 written while it held", len(got))
	}
	if s.Holding() {
		t.Error("still holding after the fence refused")
	}
}

// Two contenders for an empty lease: one wins.
func TestTwoContendersForTheLeaseOneWins(t *testing.T) {
	d := testDB(t)
	get := func() (*db.DB, error) { return d, nil }
	a, b := newDBLease(get), newDBLease(get)
	won := make(chan bool, 2)
	for _, l := range []*dbLease{a, b} {
		go func() {
			ok, err := l.tryAcquire()
			if err != nil {
				t.Error(err)
			}
			won <- ok
		}()
	}
	n := 0
	for range 2 {
		if <-won {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d winners", n)
	}
}

func TestTheOwnLeaseIsRenewedAndReleasedOnlyByItsHolder(t *testing.T) {
	d := testDB(t)
	get := func() (*db.DB, error) { return d, nil }
	a, b := newDBLease(get), newDBLease(get)
	if ok, err := a.tryAcquire(); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := b.renew(); ok {
		t.Error("a stranger renewed it")
	}
	if ok, _ := b.held(); ok {
		t.Error("a stranger holds it")
	}
	if err := b.release(); err != nil || leaseHolder(t, d) != a.owner {
		t.Errorf("a stranger's release: %v, holder %q", err, leaseHolder(t, d))
	}
	if ok, err := a.renew(); !ok || err != nil {
		t.Errorf("renew: %v %v", ok, err)
	}
	if err := a.release(); err != nil || leaseHolder(t, d) != "" {
		t.Errorf("release: %v, holder %q", err, leaseHolder(t, d))
	}
	if ok, _ := a.held(); ok {
		t.Error("held after the release")
	}
}
