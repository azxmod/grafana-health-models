package azure

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Page reads that run out of their own time while Azure is slow don't open the breaker, however many at once: the
// caller's deadline says nothing of whether Azure answers. Nor does a deadline while the body is read.
func TestCallersDeadlinesNeverOpenTheBreaker(t *testing.T) {
	f, c := newFakeARM(t)
	f.mode.Store("slow")
	f.delay.Store(int64(time.Second))
	for round := range 3 {
		var wg sync.WaitGroup
		for range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
				defer cancel()
				if err := c.get(ctx); !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("round %d: %v", round, err)
				}
			}()
		}
		wg.Wait()
	}
	if c.Unreachable() {
		t.Fatal("concurrent page timeouts opened the breaker")
	}
	if err := c.get(t.Context()); err != nil { // not failed fast: it answers, slowly
		t.Fatalf("a read after the timeouts: %v", err)
	}

	// headers arrive, the body stalls past the caller's limit
	stall := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer stall.Close()
	c2 := NewTestClient(stall.URL, stall.Client())
	for range 4 {
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
		_ = c2.get(ctx)
		cancel()
	}
	if c2.Unreachable() {
		t.Error("deadlines while reading a body opened the breaker")
	}
	if st := c2.ReadStats(); len(st) != 1 || st[0].Failed != 4 {
		t.Errorf("the timeouts are counted once each as failed: %+v", st)
	}
}

// An Azure that sends no headers within headerTimeout, with no limit of the caller's, is one that doesn't answer.
func TestNoResponseHeadersOpenTheBreaker(t *testing.T) {
	old := headerTimeout
	headerTimeout = 60 * time.Millisecond
	defer func() { headerTimeout = old }()
	f, c := newFakeARM(t)
	f.mode.Store("slow")
	f.delay.Store(int64(5 * time.Second))
	for range breakerFails {
		if err := c.get(t.Context()); err == nil {
			t.Fatal("answered")
		}
	}
	if !c.Unreachable() {
		t.Error("three requests without headers didn't open the breaker")
	}
}

// Requests admitted before the breaker opened, failing after the cool-off, don't open it again for longer; a failed probe does.
func TestInFlightFailuresDoNotReopenTheBreaker(t *testing.T) {
	var b breaker
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	var gens []int
	for range 5 {
		g, ok := b.admit(ClassPage, now)
		if !ok {
			t.Fatal("refused while closed")
		}
		gens = append(gens, g)
	}
	for _, g := range gens[:3] {
		b.failed(g, now)
	}
	if !b.open(now) || b.trips != 1 {
		t.Fatalf("open %v, trips %d", b.open(now), b.trips)
	}
	until := b.openUntil
	now = now.Add(breakerCool + time.Second)
	b.failed(gens[3], now) // admitted before the trip
	b.failed(gens[4], now)
	if b.trips != 1 || !b.openUntil.Equal(until) {
		t.Fatalf("in-flight failures re-tripped: trips %d, openUntil %v (was %v)", b.trips, b.openUntil, until)
	}
	g, ok := b.admit(ClassPage, now) // the probe
	if !ok {
		t.Fatal("no probe after the cool-off")
	}
	if _, ok := b.admit(ClassPage, now); ok {
		t.Error("a second request went through as well as the probe")
	}
	b.failed(g, now)
	if b.trips != 2 || !b.openUntil.Equal(now.Add(2*breakerCool)) {
		t.Errorf("a failed probe: trips %d, until +%v; want 2 and a doubled cool-off", b.trips, b.openUntil.Sub(now))
	}
}

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

// A failure to sign in says so, never opens the breaker, and is logged and counted as one.
func TestSignInFailureIsNotUnreachable(t *testing.T) {
	cause := errors.New("the identity endpoint refused")
	c := NewTestClient("https://arm.example", &http.Client{Transport: failingTransport{fmt.Errorf("failed to retrieve Azure access token: %w", cause)}})
	for range 5 {
		err := c.get(t.Context())
		if err == nil || !strings.Contains(err.Error(), "failed to retrieve Azure access token") || errors.Is(err, ErrUnreachable) {
			t.Fatalf("err = %v; want the sign-in error", err)
		}
	}
	if c.Unreachable() {
		t.Error("sign-in failures opened the breaker")
	}
	// a refused connection does
	c = NewTestClient("https://arm.example", &http.Client{Transport: failingTransport{errors.New("dial tcp: connection refused")}})
	for range breakerFails {
		_ = c.get(t.Context())
	}
	if !c.Unreachable() {
		t.Error("refused connections didn't open the breaker")
	}
}
