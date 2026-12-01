package state

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// lose makes s lose the lease the way a stalled holder does: another instance's lease names the lock, and s's next
// write finds out.
func lose(t *testing.T, s *Store, d *db.DB, dur time.Duration) {
	t.Helper()
	foreignLease(t, d, dur)
	if _, err := s.Put(KindCard, "x", Any, Any); !errors.Is(err, ErrNotHolder) {
		t.Fatalf("a write after losing the lease: %v", err)
	}
	select {
	case <-s.Lapsed():
	default:
		t.Fatal("Lapsed is not closed after the loss")
	}
}

func TestAStoreThatLostTheLeaseTakesItBackOnceTheOtherStopsRenewing(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	s := Open(Use(d))
	run(t, s)
	lose(t, s, d, leaseTTL) // the other holder renewed once and then stopped
	if s.Lost() == "" || s.Holding() {
		t.Errorf("holding %v, lost %q", s.Holding(), s.Lost())
	}
	taken := make(chan error, 1)
	start := time.Now()
	go func() { taken <- s.Run(context.Background()) }()
	select {
	case err := <-taken:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("never took the state back")
	}
	if took := time.Since(start); took < leaseTTL/2 {
		t.Errorf("taken back after %v, before the other's lease could have expired", took)
	}
	if !s.Holding() || s.Lost() != "" {
		t.Errorf("holding %v, lost %q", s.Holding(), s.Lost())
	}
	select {
	case <-s.Ready():
	default:
		t.Error("Ready is not closed after the retake")
	}
	if _, err := s.Put(KindCard, "x", Any, Any); err != nil {
		t.Errorf("a write after the retake: %v", err)
	}
	// A second loss is handled the same way (the other's lease has expired already)
	lose(t, s, d, -time.Second)
	run(t, s)
	if !s.Holding() {
		t.Error("not holding after the second retake")
	}
	s.Release()
}

func TestAStoreThatLostTheLeaseNeverWritesWhileTheOtherRenews(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	s := Open(Use(d))
	run(t, s)
	lose(t, s, d, leaseTTL)
	stop, renewing := make(chan struct{}), make(chan struct{})
	go func() { // the other holder renews
		defer close(renewing)
		for {
			select {
			case <-stop:
				return
			case <-time.After(renewEvery):
				if err := writeLease(d, leaseTTL); err != nil {
					t.Errorf("the other holder renewing: %v", err)
					return
				}
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 4*leaseTTL)
	defer cancel()
	if err := s.Run(ctx); err == nil {
		t.Error("took the state while the other renewed")
	}
	if s.Holding() {
		t.Error("holding")
	}
	if _, err := s.Put(KindCard, "y", Any, Any); !errors.Is(err, ErrNotHolder) {
		t.Errorf("a write while the other holds: %v", err)
	}
	close(stop)
	<-renewing
	s.Release()
}

// writeLease is another instance's lease, expiring in dur, written without a test's help (it may run in a goroutine).
func writeLease(d *db.DB, dur time.Duration) error { return putLease(d, "elsewhere", dur) }

// A holder on a host whose clock is ahead writes expiries that are past here, and renews them: it is alive.
func TestAHolderWhoseClockIsAheadIsNotTakenOver(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	s := Open(Use(d))
	stop, renewing := make(chan struct{}), make(chan struct{})
	if err := writeLease(d, -leaseTTL/4); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(renewing)
		for {
			select {
			case <-stop:
				return
			case <-time.After(renewEvery):
				if err := writeLease(d, -leaseTTL/4); err != nil {
					t.Errorf("the other holder renewing: %v", err)
					return
				}
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 4*leaseTTL)
	defer cancel()
	if err := s.Run(ctx); err == nil || s.Holding() {
		t.Errorf("took a lease that is renewed: %v", err)
	}
	close(stop)
	<-renewing
	// Once it stops renewing, the lease stands still and is taken within a ttl or two
	start := time.Now()
	run(t, s)
	if took := time.Since(start); took > 3*leaseTTL {
		t.Errorf("taken after %v, long after the holder stopped renewing", took)
	}
	s.Release()
}

// A hook of the take writes; the lease was replaced meanwhile. That take is over: Ready is not closed, nothing
// panics, and Run waits again and takes the lock back later.
func TestAHookThatFindsTheLeaseGoneEndsTheTake(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	s := Open(Use(d))
	first := true
	s.OnAcquire(func() {
		if first {
			first = false
			if err := writeLease(d, leaseTTL); err != nil {
				t.Errorf("the other holder: %v", err)
			}
		}
		_, _ = s.Put(KindCard, "x", Any, Any)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	// Run returned only for the second take, which the hook did not end
	if !s.Holding() || s.Lost() != "" {
		t.Errorf("holding %v, lost %q", s.Holding(), s.Lost())
	}
	select {
	case <-s.Ready():
	default:
		t.Error("Ready is not closed")
	}
	s.Release()
}

func TestADisposedStoreThatLostTheLeaseDoesNotTakeItBack(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	s := Open(Use(d))
	run(t, s)
	lose(t, s, d, leaseTTL)
	s.Release() // Dispose, or the next app instance's HandOver
	if err := s.Run(context.Background()); err == nil || s.Holding() {
		t.Fatalf("a released store took the state back: %v", err)
	}
}
