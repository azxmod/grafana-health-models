package app

import (
	"context"
	"sync"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// whileHolding runs the work functions (each blocks until its context ends) while the instance holds the state. One
// that loses it (another instance took the lease over) has them all ended, waits for the state as at the start, and
// starts them again when it holds it again: exactly one copy of each runs at a time. It returns when ctx ends or
// the store is released.
func whileHolding(ctx context.Context, st *state.Store, work ...func(context.Context)) {
	for {
		if st.Run(ctx) != nil {
			return
		}
		lapsed := st.Lapsed()
		held, stop := context.WithCancel(ctx)
		var wg sync.WaitGroup
		for _, f := range work {
			wg.Add(1)
			go func() {
				defer wg.Done()
				f(held)
			}()
		}
		select {
		case <-ctx.Done():
		case <-lapsed:
		}
		stop()
		wg.Wait() // the old ones end before new ones start
		if ctx.Err() != nil {
			return
		}
	}
}
