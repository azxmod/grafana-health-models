package azurehm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// A burst of fresh reads of one model is one read: the callers that ask while it is in flight wait for it, and a good
// answer is shared for a few seconds; a failed one is not kept.
func TestFreshCacheSharesTheReadsOfOneKey(t *testing.T) {
	var c freshCache[int]
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	var reads atomic.Int32
	release := make(chan struct{})
	read := func() (int, error) { reads.Add(1); <-release; return 7, nil }

	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, err := c.get(context.Background(), "m", clock, read); v != 7 || err != nil {
				t.Errorf("got %d, %v", v, err)
			}
		}()
	}
	for reads.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if reads.Load() != 1 {
		t.Fatalf("%d reads for 5 concurrent callers, want 1", reads.Load())
	}
	if v, _ := c.get(context.Background(), "m", clock, read); v != 7 || reads.Load() != 1 {
		t.Errorf("a caller within the reuse window read again (%d reads)", reads.Load())
	}
	now = now.Add(freshReuse + time.Second)
	if _, _ = c.get(context.Background(), "m", clock, read); reads.Load() != 2 {
		t.Errorf("a caller after the window took the old answer (%d reads)", reads.Load())
	}
	if _, _ = c.get(context.Background(), "other", clock, read); reads.Load() != 3 {
		t.Errorf("another key shared the read (%d reads)", reads.Load())
	}

	var failing freshCache[int]
	boom := errors.New("throttled")
	n := 0
	bad := func() (int, error) { n++; return 0, boom }
	_, _ = failing.get(context.Background(), "m", clock, bad)
	if _, err := failing.get(context.Background(), "m", clock, bad); !errors.Is(err, boom) || n != 2 {
		t.Errorf("a failed read was kept: %d reads, %v", n, err)
	}
}

// Fresh reads of an entity skip the snapshot too.
func TestFreshEntityBypassesTheSnapshot(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 30, 0, time.UTC)
	svc, snaps, calls := snapshotFixture(t, now)
	healthy := snapshotOfShop()
	healthy.Entities[0].Properties.HealthState = "Healthy"
	snaps.put(t, healthmodels.SnapshotModel, snapModel, healthy, now.Add(-50*time.Second))
	if e, err := svc.Entity(context.Background(), snapModel, "web"); err != nil || e.Properties.HealthState != "Healthy" || calls.Load() != 0 {
		t.Fatalf("an ordinary read: %v, %d calls; want the snapshot's entity", err, calls.Load())
	}
	if _, err := svc.Entity(healthmodels.AsFresh(context.Background()), snapModel, "web"); err == nil || calls.Load() == 0 {
		t.Fatalf("a fresh read: err %v, %d calls; want Azure asked (the stub fails it)", err, calls.Load())
	}
}
