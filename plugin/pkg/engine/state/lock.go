package state

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// retryLock is how often Run tries the lock while another instance holds it.
var retryLock = 250 * time.Millisecond

// holders are the stores of this process that hold or wait for a lock (Run until Release): a new app instance tells
// them to hand over at once (HandOver), and the process's exit releases them (ReleaseAll).
var holders = struct {
	mu sync.Mutex
	m  map[*Store]bool
}{m: map[*Store]bool{}}

// HandOver tells this process's stores to hand over now: a new app instance starts (one process runs one app, so every
// store of the process is the previous instance's, whatever its database). Each takes no new work and lets the lock go
// once its work in progress has ended, instead of when Grafana disposes it 5 s later; one still waiting stops. It
// returns at once.
func HandOver() {
	holders.mu.Lock()
	var old []*Store
	for s := range holders.m {
		old = append(old, s)
	}
	holders.mu.Unlock()
	for _, s := range old {
		slog.Info("A new instance of the plugin starts; the previous one hands the state over")
		go s.Release()
	}
}

// Run takes the lock, waiting while another instance holds it, until ctx ends or the store is released: then it
// returns an error. Taking the lock reads the state again and runs the OnAcquire functions. A store that lost the lock
// (Lapsed) is run again: it waits as at the start and takes the lock back once the other holder's lease has expired
// or the lock is gone, never while the other renews it.
func (s *Store) Run(ctx context.Context) error {
	if s.noLock {
		return nil
	}
	holders.mu.Lock()
	holders.m[s] = true
	holders.mu.Unlock()
	waiting := false
	lastErr := "" // the lock error last logged: logged again only when it changes
	for {
		s.mu.Lock()
		closing := s.closing
		s.mu.Unlock()
		if closing {
			return ErrNotHolder
		}
		var unlock func()
		var ok bool
		var err error
		if ok, err = s.lease.tryAcquire(); ok {
			unlock = func() {
				if err := s.lease.release(); err != nil {
					slog.Warn("Releasing the state's lock failed; another instance takes it once it expires", "error", err)
				}
			}
		}
		switch {
		case err != nil && err.Error() != lastErr:
			lastErr = err.Error()
			slog.Warn("The state's lock can't be read or written; trying again", "error", err)
		case err == nil:
			lastErr = ""
		}
		if ok {
			if done, err := s.take(ctx, unlock); done || err != nil {
				return err
			}
			waiting = false // the take was lost in its hooks: wait again
		} else if !waiting && err == nil {
			slog.Info("Another instance of the plugin holds the state; waiting for it")
			waiting = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryLock):
		}
	}
}

// take makes the store the holder, unless it was released (disposed) or ctx ended meanwhile: then the lock goes back
// and the error says so. It returns true when the store holds the lock and is ready; false when the take ended
// already (the state can't be read, so the lock goes back and Run tries again; or the hooks' write found the lease
// gone).
func (s *Store) take(ctx context.Context, unlock func()) (bool, error) {
	s.mu.Lock()
	if s.closing || ctx.Err() != nil {
		s.mu.Unlock()
		unlock()
		return false, ErrNotHolder
	}
	// A holder that can't read the state would write nothing and renew the lease for nothing: it lets go and tries again
	s.loadLocked(true)
	if s.readErr != "" {
		s.mu.Unlock()
		unlock()
		return false, nil
	}
	s.unlock, s.holding = unlock, true
	again := s.lost != ""
	s.lost = ""
	lapsed := make(chan struct{})
	s.lapsed = lapsed
	hooks := append([]func(){}, s.hooks...)
	s.mu.Unlock()
	go s.renew(lapsed)
	for _, f := range hooks {
		f()
	}
	// The hooks write, and a write may find the lease gone: this take is then over, and Run waits again
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.holding || s.lapsed != lapsed {
		return false, nil
	}
	if again {
		slog.Info("This instance of the plugin holds the state again")
	} else {
		slog.Info("This instance of the plugin holds the state")
	}
	close(s.ready)
	return true, nil
}

// renew keeps the lease until the store releases it, or loses it (lapsed: closed by whoever found it gone).
func (s *Store) renew(lapsed <-chan struct{}) {
	t := time.NewTicker(s.lease.renewInterval())
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-lapsed:
			return
		case <-t.C:
		}
		ok, err := s.lease.renew()
		switch {
		case err != nil:
			slog.Warn("Renewing the state's lock failed; trying again", "error", err)
		case !ok:
			s.mu.Lock()
			if s.lapsed == lapsed { // not an earlier take's goroutine, after a retake
				s.loseLocked("another instance took the state's lock over")
			}
			s.mu.Unlock()
			return
		}
	}
}

// loseLocked drops the store to not holding (s.mu held): the lease isn't its own any more, so it neither writes nor
// lets the lock go. It waits for it again once Run is called (Lapsed says when).
func (s *Store) loseLocked(why string) {
	if !s.holding {
		return
	}
	slog.Error("This instance of the plugin lost the state; it stops writing and posting until it takes it back", "reason", why)
	s.holding, s.unlock, s.lost = false, nil, why
	if s.lapsed != nil {
		close(s.lapsed)
	}
	s.ready = make(chan struct{})
}

// Lapsed is closed when the store loses the lock it took. Read right after Run returns, it is that take's: its
// owner stops what only the holder does, then calls Run again to take the lock back.
func (s *Store) Lapsed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lapsed
}
