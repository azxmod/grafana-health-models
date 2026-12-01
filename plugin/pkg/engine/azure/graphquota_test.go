package azure

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// quotaARM is a Resource Graph with a quota of limit requests per window, as Azure's: it says what is left in the
// headers and answers 429 with Retry-After for what is over.
type quotaARM struct {
	limit  int
	window time.Duration

	mu       sync.Mutex
	times    []time.Time
	requests int
	throttle int
}

func (q *quotaARM) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	q.mu.Lock()
	now := time.Now()
	q.requests++
	kept := q.times[:0]
	for _, t := range q.times {
		if now.Sub(t) < q.window {
			kept = append(kept, t)
		}
	}
	q.times = kept
	over := len(q.times) >= q.limit
	if !over {
		q.times = append(q.times, now)
	} else {
		q.throttle++
	}
	left := max(q.limit-len(q.times), 0)
	reset := q.window
	if len(q.times) > 0 {
		reset = q.window - now.Sub(q.times[0])
	}
	q.mu.Unlock()
	w.Header().Set("x-ms-user-quota-remaining", fmt.Sprint(left))
	w.Header().Set("x-ms-user-quota-resets-after", fmt.Sprintf("00:00:%02d", int(math.Ceil(reset.Seconds()))))
	if over {
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":"RateLimiting","message":"throttled"}}`))
		return
	}
	_, _ = w.Write([]byte(`{"data":[]}`))
}

func graphClient(t *testing.T, q *quotaARM) *Client {
	srv := httptest.NewServer(q)
	t.Cleanup(srv.Close)
	return NewTestClient(srv.URL, srv.Client())
}

func graphRead(ctx context.Context, c *Client) error {
	return c.Do(ctx, http.MethodPost, resourceGraphPath, map[string]any{"query": "x"}, nil)
}

// Page reads that would be more than the quota wait for it: no 429 is collected, and none fails.
func TestPageReadsStayInsideTheGraphQuota(t *testing.T) {
	q := &quotaARM{limit: 6, window: time.Second}
	c := graphClient(t, q)
	var wg sync.WaitGroup
	errs := make(chan error, 14)
	for range 14 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- graphRead(WithClass(t.Context(), ClassPage), c) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a page read failed: %v", err)
		}
	}
	if q.throttle != 0 || q.requests != 14 {
		t.Errorf("%d requests, %d throttled; want 14 and none", q.requests, q.throttle)
	}
}

// A rule's read is not held back by the gate: it goes while page reads wait for the quota, and may use the reserve.
func TestRuleReadDoesNotWaitForTheGraphQuota(t *testing.T) {
	q := &quotaARM{limit: 6, window: time.Second}
	c := graphClient(t, q)
	for range 6 - graphReserve { // the pages use the quota down to the reserve
		if err := graphRead(WithClass(t.Context(), ClassPage), c); err != nil {
			t.Fatal(err)
		}
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() { close(started); done <- graphRead(WithClass(t.Context(), ClassPage), c) }() // waits for the window
	<-started
	if d := c.graph.delay(ClassPage); d <= 0 { // a page's read has to wait now; the rule's doesn't
		t.Fatalf("a page would not wait: %s", d)
	}
	t0 := time.Now()
	if err := graphRead(WithClass(t.Context(), ClassRule), c); err != nil {
		t.Fatalf("the rule's read: %v", err)
	}
	if took := time.Since(t0); took > time.Second {
		t.Errorf("the rule's read waited %s", took)
	}
	select {
	case err := <-done:
		t.Errorf("the page read went through the reserve (%v)", err)
	default:
	}
	if err := <-done; err != nil {
		t.Errorf("the page read after its wait: %v", err)
	}
}

// What the headers say sets the wait: remaining at the reserve holds a page read until the reset, a rule's goes.
func TestGraphGateWaitsFromTheQuotaHeaders(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	g := newGraphGate(func() time.Time { return now })
	h := http.Header{}
	h.Set("x-ms-user-quota-remaining", "3")
	h.Set("x-ms-user-quota-resets-after", "00:00:04")
	g.note(h, 200)
	if d := g.delay(ClassPage); d != 4*time.Second {
		t.Errorf("page delay %s, want 4s", d)
	}
	if d := g.delay(ClassRule); d != 0 {
		t.Errorf("rule delay %s, want none", d)
	}
	now = now.Add(5 * time.Second)
	if d := g.delay(ClassPage); d != 0 {
		t.Errorf("after the reset: %s", d)
	}
	// a 429 holds the pages for its Retry-After, whatever the headers say
	h = http.Header{}
	h.Set("Retry-After", "7")
	g.note(h, http.StatusTooManyRequests)
	if d := g.delay(ClassPage); d != 7*time.Second {
		t.Errorf("after a 429: %s, want 7s", d)
	}
}

// A page that would wait longer than it has gets the throttle's answer at once, which callers answer with the last read.
func TestGraphGateAnswersAtOnceWhenTheWaitIsOverTheDeadline(t *testing.T) {
	g := newGraphGate(time.Now)
	h := http.Header{}
	h.Set("Retry-After", "10")
	g.note(h, http.StatusTooManyRequests)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	t0 := time.Now()
	_, err := g.enter(ctx, ClassPage)
	var e *Error
	if !errors.As(err, &e) || e.Status != http.StatusTooManyRequests || time.Since(t0) > 500*time.Millisecond {
		t.Errorf("enter: %v after %s", err, time.Since(t0))
	}
}

// A page queued behind reads that wait for the quota, until its own time is over, gets the throttle's answer (which a page
// answers with the last good read), not a bare deadline; a viewer that left gets its own cancel.
func TestQueuedPageReadAnswersAsThrottledAtItsDeadline(t *testing.T) {
	g := newGraphGate(time.Now)
	for range graphInFlight {
		g.serial <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := g.enter(ctx, ClassPage); !errors.Is(err, ErrQueued) {
		t.Errorf("deadline: %v", err)
	}
	var armErr *Error
	if err := ErrQueued; !errors.As(err, &armErr) || armErr.Status != http.StatusTooManyRequests || armErr.Code != ThrottledByQuota {
		t.Errorf("ErrQueued is %v", err)
	}
	left, leave := context.WithCancel(t.Context())
	leave()
	if _, err := g.enter(left, ClassPage); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string]time.Duration{"00:00:05": 5 * time.Second, "00:01:30": 90 * time.Second, "": 0, "x": 0, "1:2": 0} {
		if got := parseClock(in); got != want {
			t.Errorf("parseClock(%q) = %s, want %s", in, got, want)
		}
	}
}
