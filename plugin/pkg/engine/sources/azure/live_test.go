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

func alertOf(id string) []healthmodels.Alert { return []healthmodels.Alert{{ID: id}} }

// The alerts' reads are reused for alertTTL, a failure too, and clear empties the cache.
func TestAlertCacheReusesReadsAndFailures(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	var c alertCache
	calls := 0
	load := func() ([]healthmodels.Alert, error) { calls++; return alertOf("a"), nil }
	read := func(key string) ([]healthmodels.Alert, error) { return c.read(key, now, load) }

	got, _ := read("k")
	got[0].ID = "changed" // a reader's change stays its own
	if again, _ := read("k"); again[0].ID != "a" || calls != 1 {
		t.Fatalf("second read = %v after %d loads; want the cached copy", again, calls)
	}
	now = now.Add(alertTTL + time.Second)
	_, _ = read("k")
	if calls != 2 {
		t.Errorf("%d loads after the TTL; want 2", calls)
	}
	c.clear()
	_, _ = read("k")
	if calls != 3 {
		t.Errorf("%d loads after clear; want 3", calls)
	}

	boom := errors.New("boom")
	fails := 0
	failing := func() ([]healthmodels.Alert, error) { fails++; return nil, boom }
	for range 3 {
		if _, err := c.read("bad", now, failing); !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
	}
	if fails != 1 {
		t.Errorf("%d loads of a failing read; want the failure reused", fails)
	}
	// a viewer who left is not remembered
	gone := func() ([]healthmodels.Alert, error) { fails++; return nil, context.Canceled }
	_, _ = c.read("gone", now, gone)
	_, _ = c.read("gone", now, gone)
	if fails != 3 {
		t.Errorf("%d loads; a canceled read must be asked again", fails)
	}
}

// Readers at once share one load.
func TestAlertCacheSharesConcurrentLoads(t *testing.T) {
	now := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	var c alertCache
	var loads atomic.Int32
	release := make(chan struct{})
	load := func() ([]healthmodels.Alert, error) {
		loads.Add(1)
		<-release
		return alertOf("a"), nil
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.read("k", now, load)
		}()
	}
	for loads.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := loads.Load(); n != 1 {
		t.Errorf("%d loads for 8 readers at once; want 1", n)
	}
}
