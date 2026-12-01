package core

import (
	"encoding/json"
	"sync"
	"time"
)

// minGrace is the shortest time a source may take to get ready.
const minGrace = 2 * time.Minute

// graceFor is how long a source that isn't ready yet (healthmodels.ErrNotReady) may answer "no data" before it is an
// error: three checks of the alert rules, and at least two minutes (a start evaluates every signal once).
func graceFor(checkInterval time.Duration) time.Duration {
	return max(3*checkInterval, minGrace)
}

// CheckIntervalOf is the datasource's checkInterval setting (10s, 30s, 1m, 5m), 30s when unset.
func CheckIntervalOf(jsonData []byte) time.Duration {
	var s struct {
		CheckInterval string `json:"checkInterval"`
	}
	_ = json.Unmarshal(jsonData, &s)
	if d, err := time.ParseDuration(s.CheckInterval); err == nil && d > 0 {
		return d
	}
	return 30 * time.Second
}

// NotReadyTracker remembers since when each source (or model) has answered "not ready" without a read that worked
// in between, so "no data yet" is answered only for the grace period. Both alert rules query at once, hence the
// mutex. The zero value is usable and has the minimum grace.
type NotReadyTracker struct {
	mu    sync.Mutex
	grace time.Duration
	now   func() time.Time
	since map[string]time.Time
}

func NewNotReadyTracker(checkInterval time.Duration) *NotReadyTracker {
	return &NotReadyTracker{grace: graceFor(checkInterval)}
}

// Grace is how long a source may be not ready before it is an error.
func (t *NotReadyTracker) Grace() time.Duration { return t.grace }

// SetClock makes the tracker read the time from now (tests); nil: the wall clock.
func (t *NotReadyTracker) SetClock(now func() time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now = now
}

// Waiting records that key isn't ready and says whether it is still within the grace period.
func (t *NotReadyTracker) Waiting(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if t.now != nil {
		now = t.now()
	}
	if t.since == nil {
		t.since = map[string]time.Time{}
	}
	first, ok := t.since[key]
	if !ok {
		t.since[key] = now
		first = now
	}
	return now.Sub(first) < max(t.grace, minGrace)
}

// Ready records a read of key that worked.
func (t *NotReadyTracker) Ready(key string) {
	t.mu.Lock()
	delete(t.since, key)
	t.mu.Unlock()
}
