package azure

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Resource Graph limits what one user may ask in a time window (about 15 requests per 5 s by default) and says so in
// every answer: x-ms-user-quota-remaining (requests left) and x-ms-user-quota-resets-after (hh:mm:ss until the
// window is full again); a request over it is a 429 with Retry-After. Learn: "Guidance for throttled requests in
// Azure Resource Graph". The gate keeps this client's Resource Graph requests inside it instead of collecting 429s:
//   - the requests of pages and of the background go two at a time at most, and wait while the quota left is down to
//     graphReserve (or while a 429 said to wait), so what is left is the alert rules' reads;
//   - a rule's read never waits for the gate: it goes at once and may use the reserve; the answers' headers (or a 429
//     and its Retry-After, which Do waits out) set when the others may go on.
//
// A page that would wait longer than it has time for gets the throttle's answer at once (a 429 the callers answer with
// the last good read), not a wait up to its deadline.

// graphInFlight is how many page and background requests are on their way at once: two, so that one read that takes long (the
// alerts of every model) doesn't hold back the reads of a page that asks around it.
const graphInFlight = 2

// graphReserve is how many requests of the quota are left for the alert rules' reads.
const graphReserve = 3

// graphMaxWait is the longest a read waits for the quota; a longer wait is answered as throttled.
const graphMaxWait = 15 * time.Second

// ErrQueued is a page's Resource Graph request that spent its time queued behind the others waiting for the quota.
var ErrQueued error = remote(&Error{Status: http.StatusTooManyRequests, Code: ThrottledByQuota,
	Message: "Azure Resource Graph's quota is used up and other reads are waiting for it"})

// ThrottledByQuota is the code of the throttle errors the gate itself answers (not Azure's): they say what the caller's
// time allowed, so a result of one is not kept as the answer for others.
const ThrottledByQuota = "ThrottledByQuota"

// graphGate is the state of one client's Resource Graph quota.
type graphGate struct {
	now    func() time.Time
	serial chan struct{}

	mu sync.Mutex
	// remaining is the quota left as the last answer said (-1: no answer yet), valid until resetAt
	remaining int
	resetAt   time.Time
	// blockedUntil is the end of the wait a 429 asked for
	blockedUntil time.Time
}

func newGraphGate(now func() time.Time) *graphGate {
	return &graphGate{now: now, serial: make(chan struct{}, graphInFlight), remaining: -1}
}

// isGraph says whether the request path is a Resource Graph request.
func isGraph(pathAndQuery string) bool {
	return strings.Contains(pathAndQuery, "/providers/Microsoft.ResourceGraph/")
}

// delay is how long a request of the class waits before it goes.
func (g *graphGate) delay(class Class) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	var d time.Duration
	if class != ClassRule && now.Before(g.blockedUntil) {
		d = g.blockedUntil.Sub(now)
	}
	if g.remaining >= 0 && now.Before(g.resetAt) {
		left := 0
		if class != ClassRule {
			left = graphReserve
		}
		if g.remaining <= left {
			d = max(d, g.resetAt.Sub(now))
		}
	}
	return d
}

// enter waits until a request of the class may go, and returns what to call when its answer is read. A rule's read
// doesn't wait. A wait over graphMaxWait, or over the time ctx has, is a throttle error at once.
func (g *graphGate) enter(ctx context.Context, class Class) (func(), error) {
	if class == ClassRule {
		return func() {}, nil
	}
	select {
	case g.serial <- struct{}{}:
	case <-ctx.Done():
		// Queued behind a read that waits for the quota until the caller's time is over: that is the throttle's answer
		// (a page answers it with the last good read), not a bare deadline
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ErrQueued
		}
		return nil, ctx.Err()
	}
	release := func() { <-g.serial }
	for {
		d := g.delay(class)
		if d <= 0 {
			return release, nil
		}
		if dl, ok := ctx.Deadline(); d > graphMaxWait || (ok && time.Until(dl) < d) {
			release()
			return nil, remote(&Error{Status: http.StatusTooManyRequests, Code: ThrottledByQuota,
				Message: "Azure Resource Graph's quota is used up; the next read can go in " + d.Round(time.Second).String()})
		}
		if err := sleep(ctx, d); err != nil {
			release()
			return nil, err
		}
	}
}

// note takes what an answer says of the quota.
func (g *graphGate) note(h http.Header, status int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	reset := parseClock(h.Get("x-ms-user-quota-resets-after"))
	if n, err := strconv.Atoi(h.Get("x-ms-user-quota-remaining")); err == nil && reset > 0 {
		g.remaining, g.resetAt = n, now.Add(reset)
	}
	if status == http.StatusTooManyRequests {
		wait := reset
		if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil && s > 0 {
			wait = max(wait, time.Duration(s)*time.Second)
		}
		if wait <= 0 {
			wait = 5 * time.Second
		}
		g.remaining, g.resetAt = 0, now.Add(wait)
		g.blockedUntil = now.Add(wait)
	}
}

// parseClock reads "hh:mm:ss" (the quota's reset), 0 when it isn't one.
func parseClock(s string) time.Duration {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0
	}
	var d time.Duration
	for i, unit := range []time.Duration{time.Hour, time.Minute, time.Second} {
		f, err := strconv.ParseFloat(parts[i], 64)
		if err != nil || f < 0 {
			return 0
		}
		d += time.Duration(f * float64(unit))
	}
	return d
}
