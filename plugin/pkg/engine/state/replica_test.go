package state

import (
	"context"
	"testing"
	"time"
)

// A replica in another process holds the lease and renews it: the waiter sees it and says so.
func TestOtherHoldsOnceAReplicaIsSeenRenewing(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	foreignLease(t, d, leaseTTL)
	ttl, every := leaseTTL, renewEvery // read here: the goroutine may outlive the test, whose cleanup restores them
	stop := make(chan struct{})
	defer close(stop)
	go func() { // the replica's renewals
		for {
			select {
			case <-stop:
				return
			case <-time.After(every):
				_ = putLease(d, "elsewhere", ttl)
			}
		}
	}()
	waiter := Open(Use(d))
	go func() { _ = waiter.Run(context.Background()) }()
	defer waiter.Release()
	deadline := time.Now().Add(3 * time.Second)
	for !waiter.OtherHolds() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !waiter.OtherHolds() {
		t.Fatal("OtherHolds is false while another process renews the lease")
	}
}

// The previous app instance of this process renews the lease until it hands it over: it is no other replica, so a
// request meanwhile waits for the handover as before.
func TestOtherHoldsIgnoresTheInstancesOfThisProcess(t *testing.T) {
	shortLeases(t)
	d := testDB(t)
	first, second := Open(Use(d)), Open(Use(d))
	run(t, first)
	go func() { _ = second.Run(context.Background()) }()
	time.Sleep(4 * leaseTTL) // the waiter has seen the holder renew
	if second.lease.foreignRenewing() == "" {
		t.Fatal("the waiter never saw the renewals; the test proves nothing")
	}
	if second.OtherHolds() || first.OtherHolds() {
		t.Errorf("OtherHolds in one process: first %v, second %v", first.OtherHolds(), second.OtherHolds())
	}
	first.Release()
	deadline := time.Now().Add(2 * time.Second)
	for !second.Holding() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !second.Holding() || second.OtherHolds() {
		t.Errorf("after the hand-over: holding %v, OtherHolds %v", second.Holding(), second.OtherHolds())
	}
	second.Release()
}
