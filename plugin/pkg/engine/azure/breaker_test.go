package azure

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeARM is an Azure that answers by a mode: ok, drop (closes the connection), 503, or slow (answers after delay).
type fakeARM struct {
	mode     atomic.Value // string
	delay    atomic.Int64 // ns, for "slow"
	requests atomic.Int32
	inflight atomic.Int32
	peak     atomic.Int32
}

func newFakeARM(t *testing.T) (*fakeARM, *Client) {
	f := &fakeARM{}
	f.mode.Store("ok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		n := f.inflight.Add(1)
		defer f.inflight.Add(-1)
		for {
			p := f.peak.Load()
			if n <= p || f.peak.CompareAndSwap(p, n) {
				break
			}
		}
		switch f.mode.Load().(string) {
		case "drop":
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
			return
		case "503":
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case "429":
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case "slow":
			select {
			case <-time.After(time.Duration(f.delay.Load())):
			case <-r.Context().Done():
				return
			}
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return f, NewTestClient(srv.URL, srv.Client())
}

func (c *Client) get(ctx context.Context) error {
	return c.Do(ctx, http.MethodGet, "/subscriptions/s/resourceGroups/g/providers/Microsoft.CloudHealth/healthmodels/m/entities?api-version=1", nil, nil)
}

// One request that ran out of its time among answered ones opens nothing.
func TestOneSlowReadDoesNotOpenTheBreaker(t *testing.T) {
	f, c := newFakeARM(t)
	f.mode.Store("slow")
	f.delay.Store(int64(time.Second))
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := c.get(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the slow read: %v", err)
	}
	f.mode.Store("ok")
	for range 5 {
		if err := c.get(t.Context()); err != nil {
			t.Fatalf("a read after it: %v", err)
		}
	}
	if c.Unreachable() {
		t.Error("one slow read made Azure unreachable")
	}
	// Timeouts with an answer between them: still closed
	f.mode.Store("slow")
	for range 3 {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
		_ = c.get(ctx)
		cancel()
		f.mode.Store("ok")
		_ = c.get(t.Context())
		f.mode.Store("slow")
	}
	if c.Unreachable() {
		t.Error("timeouts with answers between them opened the breaker")
	}
}

// Requests in a row that can't reach Azure open it; pages fail at once, a rule's read goes through, the probe after the
// cool-off closes it.
func TestConsecutiveFailuresOpenAndRecover(t *testing.T) {
	for _, mode := range []string{"drop", "503"} {
		t.Run(mode, func(t *testing.T) {
			f, c := newFakeARM(t)
			now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
			c.obs.now = func() time.Time { return now }
			f.mode.Store(mode)
			for range breakerFails {
				if err := c.get(t.Context()); err == nil {
					t.Fatal("a failing Azure answered")
				}
			}
			if !c.Unreachable() {
				t.Fatal("not unreachable after the consecutive failures")
			}
			before := f.requests.Load()
			if err := c.get(t.Context()); !errors.Is(err, ErrUnreachable) || f.requests.Load() != before {
				t.Errorf("page read while open: %v, %d requests; want ErrUnreachable without a request", err, f.requests.Load()-before)
			}
			bg := WithClass(t.Context(), ClassBackground)
			if err := c.get(bg); !errors.Is(err, ErrUnreachable) {
				t.Errorf("background read while open: %v", err)
			}
			rule := WithClass(t.Context(), ClassRule)
			_ = c.get(rule)
			if f.requests.Load() != before+1 {
				t.Error("a rule's read didn't go to Azure while the breaker was open")
			}
			// Still failing after the cool-off: one probe, then open again for longer
			now = now.Add(breakerCool + time.Second)
			before = f.requests.Load()
			_ = c.get(t.Context())
			if err := c.get(t.Context()); !errors.Is(err, ErrUnreachable) || f.requests.Load() != before+1 {
				t.Errorf("after the cool-off: %d requests, then %v; want one probe, then fail at once", f.requests.Load()-before, err)
			}
			// Azure is back: the next probe closes it
			f.mode.Store("ok")
			now = now.Add(3 * breakerMaxCool)
			if err := c.get(t.Context()); err != nil {
				t.Fatalf("the probe: %v", err)
			}
			if c.Unreachable() || c.get(t.Context()) != nil {
				t.Error("still unreachable after Azure answered")
			}
		})
	}
}

// Azure's errors (a 403, a throttle) say it is reachable.
func TestAnswersCloseTheBreaker(t *testing.T) {
	f, c := newFakeARM(t)
	f.mode.Store("drop")
	_ = c.get(t.Context())
	_ = c.get(t.Context())
	f.mode.Store("429")
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	start := time.Now()
	err := c.get(ctx) // Retry-After 30 s is more than its time: answered at once, not waited for
	var armErr *Error
	if !errors.As(err, &armErr) || armErr.Status != 429 || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("throttled read: %v after %v", err, time.Since(start))
	}
	f.mode.Store("drop")
	_ = c.get(t.Context())
	if c.Unreachable() {
		t.Error("a throttle answer didn't reset the failures in a row")
	}
}

// The background reads keep to their places, and a page's read isn't held behind them.
func TestBackgroundReadsDoNotHoldPageReads(t *testing.T) {
	f, c := newFakeARM(t)
	f.mode.Store("slow")
	f.delay.Store(int64(150 * time.Millisecond))
	bg := WithClass(t.Context(), ClassBackground)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := c.get(bg); err != nil {
				t.Error(err)
			}
		}()
	}
	time.Sleep(50 * time.Millisecond)
	start := time.Now()
	if err := c.get(t.Context()); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 400*time.Millisecond {
		t.Errorf("a page read took %v behind a background round", took)
	}
	wg.Wait()
	if p := f.peak.Load(); p > backgroundConcurrency+1 {
		t.Errorf("%d requests in flight at once; the background's share is %d", p, backgroundConcurrency)
	}
}

// Slow and failed reads are counted by what they read, never by the resource's name.
func TestReadStatsByKind(t *testing.T) {
	f, c := newFakeARM(t)
	f.mode.Store("slow")
	f.delay.Store(int64(slowRead + 50*time.Millisecond))
	if err := c.get(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.mode.Store("503")
	_ = c.get(t.Context())
	stats := c.ReadStats()
	if len(stats) != 1 || stats[0].Kind != "Microsoft.CloudHealth/healthmodels/entities" ||
		stats[0].Requests != 2 || stats[0].Slow != 1 || stats[0].Failed != 1 || stats[0].Over != 0 {
		t.Errorf("stats = %+v", stats)
	}
}
