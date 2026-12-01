package app

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// After the instance lost the state and took it back, exactly one copy of each piece of work runs.
func TestWorkRestartsOnceAfterTheStateIsTakenBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	st := state.Open(state.Use(statetest.At(file)))
	ctx, cancel := context.WithCancel(context.Background())
	var active, started [3]atomic.Int32
	var overlap atomic.Bool
	work := make([]func(context.Context), 3)
	for i := range work {
		work[i] = func(ctx context.Context) {
			if active[i].Add(1) > 1 {
				overlap.Store(true)
			}
			started[i].Add(1)
			<-ctx.Done()
			time.Sleep(50 * time.Millisecond) // a slow stop: the next copy must wait for it
			active[i].Add(-1)
		}
	}
	done := make(chan struct{})
	go func() { whileHolding(ctx, st, work...); close(done) }()
	waitFor(t, "the work starts", func() bool { return started[0].Load() == 1 && started[1].Load() == 1 && started[2].Load() == 1 })

	// The lock is gone: the next write finds out, the work stops, the state is taken back and the work starts again
	if _, err := statetest.At(file).SQL().Exec("DELETE FROM hm_lease"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Put(state.KindCard, "x", "y", state.Any); err == nil {
		t.Fatal("wrote without the lease")
	}
	waitFor(t, "the work restarts", func() bool { return started[0].Load() == 2 && started[1].Load() == 2 && started[2].Load() == 2 })
	for i := range active {
		if active[i].Load() != 1 {
			t.Errorf("work %d: %d copies running", i, active[i].Load())
		}
	}
	if overlap.Load() {
		t.Error("a new copy started before the old one ended")
	}
	cancel()
	<-done
	st.Release()
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
