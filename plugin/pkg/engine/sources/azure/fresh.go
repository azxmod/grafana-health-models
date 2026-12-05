package azurehm

import (
	"context"
	"sync"
	"time"
)

// freshReuse is how long a fresh read (healthmodels.AsFresh: the states of a firing alert's image) is shared: a burst of
// alerts of one model, or of models that nest one, is one read of each model, not one per image.
const freshReuse = 5 * time.Second

// freshCache shares fresh reads of the same key: callers that ask while one is in flight wait for it, and callers within
// freshReuse of a good one take its answer. A failed read is not kept: the next caller reads again. The zero value is ready.
type freshCache[T any] struct {
	mu      sync.Mutex
	entries map[string]*freshEntry[T]
}

type freshEntry[T any] struct {
	done chan struct{}
	at   time.Time
	val  T
	err  error
}

// get is the answer for key: a shared one, or read's.
func (c *freshCache[T]) get(ctx context.Context, key string, now func() time.Time, read func() (T, error)) (T, error) {
	c.mu.Lock()
	if e := c.entries[key]; e != nil {
		select {
		case <-e.done:
			if e.err == nil && now().Sub(e.at) < freshReuse {
				c.mu.Unlock()
				return e.val, nil
			}
		default:
			// in flight: wait for it, within this caller's own deadline
			c.mu.Unlock()
			select {
			case <-e.done:
				if e.err == nil {
					return e.val, nil
				}
			case <-ctx.Done():
				var zero T
				return zero, ctx.Err()
			}
			return read()
		}
	}
	e := &freshEntry[T]{done: make(chan struct{})}
	if c.entries == nil {
		c.entries = map[string]*freshEntry[T]{}
	}
	c.entries[key] = e
	c.mu.Unlock()
	e.val, e.err = read()
	e.at = now()
	close(e.done)
	if e.err != nil {
		c.mu.Lock()
		if c.entries[key] == e {
			delete(c.entries, key)
		}
		c.mu.Unlock()
	}
	return e.val, e.err
}
