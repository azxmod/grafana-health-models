package azure

import (
	"sync"
	"time"
)

// The breaker keeps the plugin from asking an Azure that doesn't answer, one request after the other, each waiting for
// its own timeout. It opens after breakerFails requests in a row that couldn't reach Azure (no connection, a timeout, a
// 502, 503 or 504), and any answer from Azure (whatever its status) closes it: one slow read among answered ones
// opens nothing. While it is open the requests of pages and of the background reads fail at once with ErrUnreachable;
// an alert rule's reads (ClassRule) always go to Azure, because a rule that is answered "unreachable" without asking
// can't tell Azure's alerts are still there. After the cool-off (10 s, doubling with each probe that fails, to a
// minute) one request goes through as the probe, the others still fail at once; its answer closes the breaker or opens
// it again.

const (
	breakerFails   = 3
	breakerCool    = 10 * time.Second
	breakerMaxCool = time.Minute
	// breakerProbeHold is how long one probe may take before another is let through
	breakerProbeHold = 15 * time.Second
)

// ErrUnreachable is what a request fails with while the breaker is open: Azure's failure, as the one it stands for (the
// datasource answers it as a downstream error). The SDK's retry policy doesn't retry it.
var ErrUnreachable error = &RemoteError{Err: unreachableError{}}

type unreachableError struct{}

func (unreachableError) Error() string { return "Azure could not be reached a moment ago" }

// NonRetriable tells the SDK's retry policy not to ask again.
func (unreachableError) NonRetriable() {}

type breaker struct {
	mu sync.Mutex
	// gen changes when the breaker opens or closes: a request that was admitted before says nothing about what comes after
	gen        int
	fails      int
	trips      int
	openUntil  time.Time
	probeUntil time.Time
}

// admit says whether a request of the class may go to Azure now, and the breaker's generation it goes in; the first
// after the cool-off is the probe.
func (b *breaker) admit(class Class, now time.Time) (gen int, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if class == ClassRule || b.fails < breakerFails {
		return b.gen, true
	}
	if now.Before(b.openUntil) || now.Before(b.probeUntil) {
		return b.gen, false
	}
	b.probeUntil = now.Add(breakerProbeHold)
	return b.gen, true
}

// open says whether requests fail at once now (a probe not yet let through counts as closed).
func (b *breaker) open(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fails >= breakerFails && now.Before(b.openUntil)
}

// answered is a request Azure answered: reachable.
func (b *breaker) answered() {
	b.mu.Lock()
	if b.fails > 0 {
		b.gen++
	}
	b.fails, b.trips = 0, 0
	b.openUntil, b.probeUntil = time.Time{}, time.Time{}
	b.mu.Unlock()
}

// failed is a request of the generation that couldn't reach Azure; one admitted before the breaker last opened or closed
// is not counted: it was on its way when the others failed, and says nothing of the probe.
func (b *breaker) failed(gen int, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if gen != b.gen {
		return
	}
	b.fails++
	// A rule's read that fails while it is open doesn't open it again until the cool-off is over
	if b.fails < breakerFails || (b.fails > breakerFails && now.Before(b.openUntil)) {
		return
	}
	b.gen++
	b.trips = min(b.trips+1, 10)
	b.openUntil = now.Add(min(breakerCool<<(b.trips-1), breakerMaxCool))
	b.probeUntil = time.Time{}
}
