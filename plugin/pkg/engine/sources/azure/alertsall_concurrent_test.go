package azurehm

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// fakeRead is the shared read with its completion under the test's control: every read says it started and waits to be
// released (or, with free set, answers at once after a short time), and the number running at once is counted.
type fakeRead struct {
	mu         sync.Mutex
	froms      []time.Time
	running    int
	maxRunning int
	started    chan time.Time
	release    chan struct{}
	free       bool
	list       func(from time.Time) []healthmodels.Alert
	panicWith  any
	untilDone  bool
}

func newFakeRead() *fakeRead {
	return &fakeRead{started: make(chan time.Time, 100), release: make(chan struct{}, 100),
		list: func(time.Time) []healthmodels.Alert {
			return []healthmodels.Alert{{ID: "a", ModelID: "m", Fired: time.Now()}}
		}}
}

func (f *fakeRead) read(ctx context.Context, from time.Time) ([]healthmodels.Alert, bool, error) {
	f.mu.Lock()
	f.froms = append(f.froms, from)
	f.running++
	f.maxRunning = max(f.maxRunning, f.running)
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.running--; f.mu.Unlock() }()
	f.started <- from
	if f.panicWith != nil {
		panic(f.panicWith)
	}
	switch {
	case f.untilDone:
		<-ctx.Done()
		return nil, false, ctx.Err()
	case f.free:
		time.Sleep(20 * time.Millisecond)
	default:
		select {
		case <-f.release:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	return f.list(from), false, nil
}

func (f *fakeRead) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.froms) }

func fakeService(t *testing.T, f *fakeRead) *Service {
	s, _ := graphService(t)
	s.readAll = f.read
	return s
}

// A asks an hour, B a week while A's read runs, C a day while both wait: one read at a time, and the next one is for the
// week, which answers B and C; no duplicate week-long read starts and the hour's read never replaces the week's.
func TestWiderAskerWaitsForTheRunningReadAndTheNextIsForTheWiderRange(t *testing.T) {
	f := newFakeRead()
	s := fakeService(t, f)
	now := time.Now()
	errs := make(chan error, 3)
	ask := func(back time.Duration) {
		go func() {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			_, err := s.sinceAll(ctx, now.Add(-back))
			errs <- err
		}()
	}
	ask(time.Hour)
	<-f.started // L1 runs
	ask(7 * 24 * time.Hour)
	ask(24 * time.Hour)
	waitFor(t, func() bool { return s.shared.waiting() >= 3 }) // A, B and C are waiting
	if f.count() != 1 {
		t.Fatalf("%d reads started while the first runs, want 1", f.count())
	}
	f.release <- struct{}{} // L1 ends: the hour's list
	week := <-f.started     // the next read is for the widest wanted range
	if want := now.Add(-7 * 24 * time.Hour).Truncate(time.Minute); week.After(want) {
		t.Errorf("the next read reaches back to %s, want %s or earlier", week, want)
	}
	if f.count() != 2 || f.maxRunning != 1 {
		t.Errorf("%d reads, %d at once", f.count(), f.maxRunning)
	}
	f.release <- struct{}{}
	for range 3 {
		if err := <-errs; err != nil {
			t.Errorf("an asker: %v", err)
		}
	}
	if f.count() != 2 || s.shared.from.After(week) {
		t.Errorf("%d reads; kept list from %s, want %s", f.count(), s.shared.from, week)
	}
}

// Many callers at once with ranges from an hour to 30 days: the reads are few, one at a time, and every caller is answered.
func TestParallelCallersWithMixedRangesMakeFewReadsOneAtATime(t *testing.T) {
	f := newFakeRead()
	f.free = true
	s := fakeService(t, f)
	now := time.Now()
	var wg sync.WaitGroup
	var failed atomic.Int32
	for i := range 60 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			back := time.Duration(1+i%30) * 24 * time.Hour / time.Duration(1+i%4)
			if _, err := s.sinceAll(ctx, now.Add(-back)); err != nil {
				failed.Add(1)
			}
		}()
	}
	wg.Wait()
	if failed.Load() != 0 || f.maxRunning != 1 || f.count() > 4 {
		t.Errorf("%d failed, %d at once, %d reads", failed.Load(), f.maxRunning, f.count())
	}
}

// Every successful read is kept, as narrow as it is: it starts at the widest ask of the last minutes (the reach), so a
// narrower one means that ask is over.
func TestEverySuccessfulReadIsKept(t *testing.T) {
	f := newFakeRead()
	f.free = true
	s := fakeService(t, f)
	clock := time.Now()
	s.now = func() time.Time { return clock }
	if _, err := s.sinceAll(t.Context(), clock.Add(-7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	wide := s.shared.from
	f.list = func(time.Time) []healthmodels.Alert { return nil }
	clock = clock.Add(sharedReach + time.Minute)
	if _, err := s.sinceAll(t.Context(), clock.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !s.shared.from.After(wide) || s.shared.size() != 0 {
		t.Errorf("the newer, narrower read was not kept: from %s, %d alerts", s.shared.from, s.shared.size())
	}
}

// A read that ends is not the current one when another began: it must not clear it (identity).
func TestAFinishedReadClearsOnlyItself(t *testing.T) {
	f := newFakeRead()
	f.free = true
	s := fakeService(t, f)
	other := &sharedLoad{from: time.Now(), done: make(chan struct{})}
	s.shared.cur = other
	s.runShared(&sharedLoad{from: time.Now().Add(-time.Hour), done: make(chan struct{})})
	if s.shared.cur != other {
		t.Error("a read that wasn't the current one ended it")
	}
}

// A read that runs out of its budget is remembered for a while: the next asker gets the error at once, not another read.
func TestSlowReadIsRememberedAndNotStartedAgain(t *testing.T) {
	defer func(d time.Duration) { sharedLoadBudget = d }(sharedLoadBudget)
	sharedLoadBudget = 50 * time.Millisecond
	f := newFakeRead()
	f.untilDone = true
	s := fakeService(t, f)
	now := time.Now()
	if _, err := s.sinceAll(t.Context(), now.Add(-time.Hour)); err == nil {
		t.Fatal("a read over its budget was no error")
	}
	for range 5 {
		if _, err := s.sinceAll(t.Context(), now.Add(-time.Hour)); !errors.Is(err, errSharedSlow) {
			t.Errorf("next asker: %v", err)
		}
	}
	if f.count() != 1 {
		t.Errorf("%d reads, want 1", f.count())
	}
}

// A panic in the read is a failure: the asker is answered, the read ends, and the next asker gets that failure.
func TestPanicInTheSharedReadIsAFailureNotACrash(t *testing.T) {
	f := newFakeRead()
	f.panicWith = "secret-resource-name"
	s := fakeService(t, f)
	now := time.Now()
	_, err := s.sinceAll(t.Context(), now.Add(-time.Hour))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("the asker's answer: %v", err)
	}
	if _, err := s.sinceAll(t.Context(), now.Add(-time.Hour)); err == nil || f.count() != 1 {
		t.Errorf("next asker: %v after %d reads", err, f.count())
	}
	if s.shared.cur != nil {
		t.Error("the read didn't end")
	}
}

// A page of 33 models that finds the shared read slow asks nothing per model: one error for the page, 0 reads of a model.
func TestPageOfManyModelsNeverReadsPerModel(t *testing.T) {
	f := newFakeRead() // never released: the shared read stays busy
	s, g := graphService(t)
	s.readAll = f.read
	now := time.Now()
	ctx, cancel := context.WithTimeout(healthmodels.AsMultiModelRead(t.Context()), 300*time.Millisecond)
	defer cancel()
	var wg sync.WaitGroup
	var failed atomic.Int32
	for i := range shopModels {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Alerts(ctx, shopModel(i), "", now.Add(-time.Hour), now); err != nil {
				failed.Add(1)
			}
		}()
	}
	wg.Wait()
	if g.requests.Load() != 0 || failed.Load() != shopModels {
		t.Errorf("%d reads of Azure, %d of %d models failed", g.requests.Load(), failed.Load(), shopModels)
	}
	if f.count() != 1 {
		t.Errorf("%d shared reads", f.count())
	}
}

// A page of one model that found the shared read busy asks for its model once, through the cached read, which another
// caller reuses.
func TestSingleModelPageAsksAroundABusyReadThroughTheCache(t *testing.T) {
	f := newFakeRead()
	s, g := graphService(t)
	s.readAll = f.read
	now := time.Now()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
			defer cancel()
			if got, err := s.Alerts(ctx, shopModel(2), "", now.Add(-time.Hour), now); err != nil || len(got) == 0 {
				t.Errorf("%d alerts, %v", len(got), err)
			}
		}()
	}
	wg.Wait()
	if g.requests.Load() != 1 || !strings.Contains(g.queries[0], "tolower(tostring(e.targetResource))") {
		t.Errorf("%d reads of Azure, want the model's one", g.requests.Load())
	}
}

// Resource Graph answering 500: the shared read is asked once per 15 s however many pages ask, then the error is the answer.
func TestFailingResourceGraphIsAskedOncePerReuse(t *testing.T) {
	s, g := graphService(t)
	g.status.Store(500)
	clock := time.Now()
	s.now = func() time.Time { return clock }
	ask := func() {
		var wg sync.WaitGroup
		for i := range 10 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := s.Alerts(t.Context(), shopModel(i), "", clock.Add(-time.Hour), clock); err == nil {
					t.Error("no error from a failing Resource Graph")
				}
			}()
		}
		wg.Wait()
	}
	ask()
	ask()
	if g.requests.Load() != 1 {
		t.Fatalf("%d reads in the reuse, want 1", g.requests.Load())
	}
	clock = clock.Add(alertTTL + time.Second)
	ask()
	if g.requests.Load() != 2 {
		t.Errorf("%d reads after the reuse, want 2", g.requests.Load())
	}
}

// waitFor polls until cond holds (the test's own limit, not a guess at ordering).
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the awaited state never came")
		}
	}
}

// The gate's own throttle answer is kept as the shared read's failure for a moment: askers don't start reads it refuses.
func TestGateThrottleIsKeptSoAskersDoNotStartRefusedReads(t *testing.T) {
	f := newFakeRead()
	s := fakeService(t, f)
	s.readAll = func(context.Context, time.Time) ([]healthmodels.Alert, bool, error) {
		f.mu.Lock()
		f.froms = append(f.froms, time.Time{})
		f.mu.Unlock()
		return nil, false, azure.ErrQueued
	}
	now := time.Now()
	for range 6 {
		if _, err := s.sinceAll(t.Context(), now.Add(-time.Hour)); err == nil {
			t.Fatal("the gate's refusal was no error")
		}
	}
	if f.count() != 1 {
		t.Errorf("%d reads started, want 1", f.count())
	}
}
