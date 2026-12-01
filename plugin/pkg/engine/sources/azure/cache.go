package azurehm

import (
	"cmp"
	"sync"
	"time"
)

// ttlCacheMax is how many entries a ttlCache keeps unless it names its own max: a bound on memory.
const ttlCacheMax = 2000

// ttlCache holds values by key until their time is up: the one expiring cache of this package (signal definitions,
// entity histories, annotations, tenants, endpoints, failures). The zero value is ready. The time is the caller's, so
// tests move it, and so is each value's ttl (a failure is kept shorter than an answer). Callers must not change a
// returned value (a slice, a map) in place.
type ttlCache[V any] struct {
	mu sync.Mutex
	// max is how many entries it keeps; zero: ttlCacheMax
	max     int
	entries map[string]ttlEntry[V]
}

type ttlEntry[V any] struct {
	value   V
	expires time.Time
}

// get is the value put under key that has not expired at now.
func (c *ttlCache[V]) get(key string, now time.Time) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || now.After(e.expires) {
		var none V
		return none, false
	}
	return e.value, true
}

// put keeps v under key until now plus ttl. A full cache first drops what has expired; when all are fresh it starts
// over (what it holds is cheap to read again).
func (c *ttlCache[V]) put(key string, v V, now time.Time, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]ttlEntry[V]{}
	}
	limit := cmp.Or(c.max, ttlCacheMax)
	if len(c.entries) >= limit {
		for k, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= limit {
			clear(c.entries)
		}
	}
	c.entries[key] = ttlEntry[V]{value: v, expires: now.Add(ttl)}
}
