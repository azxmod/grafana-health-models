package healthmodels

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

var s0 = time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)

func TestAlignedSlots(t *testing.T) {
	w := AlignedSlots(s0.Add(5*time.Hour+30*time.Minute), s0.Add(25*time.Hour), 12*time.Hour)
	if len(w) != 3 || !w[0].Start.Equal(s0) || !w[2].End.After(s0.Add(25*time.Hour)) {
		t.Fatalf("slots = %+v", w)
	}
}

func slots(n int) []Slot {
	return AlignedSlots(s0, s0.Add(time.Duration(n)*time.Hour), time.Hour)
}

func TestReadSettledTakesSettledSlotsFromTheStoreAndAsksForTheRest(t *testing.T) {
	st := &MemorySettled{}
	key := SettledKey{Source: "x", Model: "m", Kind: "k"}
	var calls atomic.Int32
	fetch := func(_ context.Context, s Slot) (int, bool, error) {
		calls.Add(1)
		return int(s.Start.Unix() / 3600 % 1000), true, nil
	}
	now := s0.Add(5*time.Hour + 30*time.Minute)
	settle := now.Add(-10 * time.Minute) // slots ending by 5:20: the first five

	first, hits, err := ReadSettled(t.Context(), st, key, slots(6), settle, 3, fetch)
	if err != nil || hits != 0 || len(first) != 6 || calls.Load() != 6 {
		t.Fatalf("cold: %v hits %d calls %d", err, hits, calls.Load())
	}
	if n := st.Windows(key); n != 5 {
		t.Fatalf("stored %d windows, want the 5 settled (not the live edge)", n)
	}
	calls.Store(0)
	again, hits, err := ReadSettled(t.Context(), st, key, slots(6), settle, 3, fetch)
	if err != nil || hits != 5 || calls.Load() != 1 {
		t.Fatalf("warm: %v hits %d calls %d, want 5 hits and the live slot asked", err, hits, calls.Load())
	}
	for i := range first {
		if first[i] != again[i] {
			t.Errorf("slot %d: %d then %d", i, first[i], again[i])
		}
	}
	// A longer read asks only for what is new
	calls.Store(0)
	if _, hits, _ := ReadSettled(t.Context(), st, key, slots(8), settle.Add(2*time.Hour), 3, fetch); hits != 5 || calls.Load() != 3 {
		t.Errorf("longer: hits %d calls %d, want 5 and 3", hits, calls.Load())
	}
}

func TestReadSettledStoresOnlyWholeWindowsOfCallsThatSucceeded(t *testing.T) {
	st := &MemorySettled{}
	key := SettledKey{Source: "x", Kind: "k"}
	settle := s0.Add(10 * time.Hour)
	boom := errors.New("boom")
	_, _, err := ReadSettled(t.Context(), st, key, slots(4), settle, 1, func(_ context.Context, s Slot) (int, bool, error) {
		if s.Start.Equal(s0.Add(3 * time.Hour)) {
			return 0, false, boom
		}
		return 1, true, nil
	})
	// The slots that were read whole are kept, the one that failed is not
	if !errors.Is(err, boom) || st.Windows(key) != 3 {
		t.Fatalf("a failed read: err %v, stored %d; want the 3 slots read before it", err, st.Windows(key))
	}
	if ws, _ := st.Settled(t.Context(), key, s0.Add(3*time.Hour), s0.Add(4*time.Hour)); len(ws) != 0 {
		t.Fatalf("the failed slot was stored: %+v", ws)
	}
	st = &MemorySettled{}
	// An answer that isn't complete (a truncated window) isn't stored; the others are
	_, _, err = ReadSettled(t.Context(), st, key, slots(4), settle, 2, func(_ context.Context, s Slot) (int, bool, error) {
		return 1, !s.Start.Equal(s0), nil
	})
	if err != nil || st.Windows(key) != 3 {
		t.Fatalf("incomplete: err %v, stored %d, want 3", err, st.Windows(key))
	}
}

func TestReadSettledWorksWithoutAStoreOrWithAFailingOne(t *testing.T) {
	fetch := func(_ context.Context, s Slot) (int, bool, error) { return 7, true, nil }
	for name, st := range map[string]SettledStore{"none": nil, "failing": &MemorySettled{Fail: errors.New("down")}} {
		out, hits, err := ReadSettled(t.Context(), st, SettledKey{Source: "x", Kind: "k"}, slots(3), s0.Add(10*time.Hour), 2, fetch)
		if err != nil || hits != 0 || len(out) != 3 || out[2] != 7 {
			t.Errorf("%s: %v %d %v", name, err, hits, out)
		}
	}
}

// A slot is stored as soon as its call has succeeded: a read canceled later keeps what it got.
func TestReadSettledKeepsWhatACanceledReadGot(t *testing.T) {
	st := &MemorySettled{}
	key := SettledKey{Source: "x", Kind: "k"}
	ctx, cancel := context.WithCancel(t.Context())
	_, _, err := ReadSettled(ctx, st, key, slots(4), s0.Add(10*time.Hour), 1, func(ctx context.Context, s Slot) (int, bool, error) {
		if ctx.Err() != nil {
			return 0, false, ctx.Err()
		}
		if s.Start.Equal(s0.Add(2 * time.Hour)) {
			cancel()
			return 0, false, ctx.Err()
		}
		return 1, true, nil
	})
	if err == nil || st.Windows(key) != 2 {
		t.Fatalf("a canceled read: %v, stored %d; want the 2 finished slots", err, st.Windows(key))
	}
}

// A stored window is the one asked for only when its end matches: another window size of the series isn't read.
func TestReadSettledIgnoresAWindowOfAnotherSize(t *testing.T) {
	st := &MemorySettled{}
	key := SettledKey{Source: "x", Kind: "k"}
	_ = st.Settle(t.Context(), key, []SettledWindow{{Start: s0, End: s0.Add(12 * time.Hour), Body: []byte(`99`)}})
	got, hits, err := ReadSettled(t.Context(), st, key, slots(1), s0.Add(10*time.Hour), 1, func(context.Context, Slot) (int, bool, error) { return 5, true, nil })
	if err != nil || hits != 0 || got[0] != 5 {
		t.Errorf("got %v, %d hits, %v; want the fetched 5", got, hits, err)
	}
}
