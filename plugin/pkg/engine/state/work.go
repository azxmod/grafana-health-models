package state

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// releaseWait is how long Release waits for the work begun (Begin) to end before it lets the lock go anyway.
var releaseWait = 3 * time.Minute

// Ready is closed once the store holds the lock (a new channel while it has lost it: Run takes it back).
func (s *Store) Ready() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready
}

// Wait waits until the store holds the lock, or ctx ends.
func (s *Store) Wait(ctx context.Context) error {
	select {
	case <-s.Ready():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// OtherHolds is whether another instance holds the lock and renews it, and lives in another process: a replica,
// which keeps it for as long as it runs. A request that may write then doesn't wait for the lock. The previous app
// instance of this process (a settings save made a new one) renews it too until it hands it over, in under a second:
// a store of this process doesn't count, a request meanwhile waits as before.
func (s *Store) OtherHolds() bool {
	s.mu.Lock()
	if s.holding || s.closing || s.lease == nil {
		s.mu.Unlock()
		return false
	}
	other := s.lease.foreignRenewing()
	s.mu.Unlock()
	if other == "" {
		return false
	}
	holders.mu.Lock()
	defer holders.mu.Unlock()
	for st := range holders.m {
		if st.lease != nil && st.lease.id() == other {
			return false
		}
	}
	return true
}

// Holding is whether the store holds the lock now.
func (s *Store) Holding() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.holding
}

// Begin starts a piece of work that may write (a notification, a watcher round, a saved change): Release waits for it
// to end. It fails while the store doesn't hold the lock or is releasing it.
func (s *Store) Begin() (done func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.holding || s.closing {
		return nil, ErrNotHolder
	}
	s.work.Add(1)
	var once sync.Once
	return func() { once.Do(s.work.Done) }, nil
}

// Release lets the lock go once the work begun has ended (at most releaseWait): on Dispose, when a new instance of
// this process takes over, or at the process's exit. No work begins after it, and a store still waiting stops.
func (s *Store) Release() {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		<-s.done // the release in progress (a hand-over's) ends first, for a caller that closes the database after
		return
	}
	s.closing = true
	close(s.stop)
	s.mu.Unlock()
	ended := make(chan struct{})
	go func() { s.work.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(releaseWait):
		slog.Error("Letting the state go while work of this instance still runs: a card it posts now isn't " +
			"recorded, and the next instance lists its post as interrupted")
	}
	s.mu.Lock()
	if s.holding && s.unlock != nil {
		s.unlock()
	}
	s.holding, s.unlock = false, nil
	s.mu.Unlock()
	holders.mu.Lock()
	delete(holders.m, s)
	holders.mu.Unlock()
	close(s.done)
}

// ReleaseAll releases the stores of this process within d: the process is exiting.
func ReleaseAll(d time.Duration) {
	holders.mu.Lock()
	var all []*Store
	for s := range holders.m {
		all = append(all, s)
	}
	holders.mu.Unlock()
	done := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for _, s := range all {
			wg.Add(1)
			go func() { defer wg.Done(); s.Release() }()
		}
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}
