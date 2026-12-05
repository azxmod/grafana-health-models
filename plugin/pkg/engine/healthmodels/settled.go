package healthmodels

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"
)

// What a source returned for a time that has settled (it ended long enough ago for late points to be in) doesn't change:
// the plugin keeps it in its database (hm_settled, docs/contributing/design/database.md#settled-reads) and a read asks the source
// only for the windows it doesn't have and for the live edge. The store is source-neutral; each source says what its
// reads are keyed by (SettledKey) and how long a window takes to settle.

// SettledKey names a series of settled reads: one kind of read of one source's model, entity and signal. Version is
// the version of what the reply depends on besides the key (a signal chart's query, its grain): a changed definition
// is another series and starts fresh. Model is the model's full ID, and may be empty for a read not tied to a model
// (Resource Health events: Entity is then the resource).
type SettledKey struct {
	Source  string `json:"source"`
	Model   string `json:"model"`
	Entity  string `json:"entity"`
	Signal  string `json:"signal"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
}

// The kinds of settled read.
const (
	SettledSignalHistory  = "signal-history"
	SettledReplay         = "signal-replay"
	SettledMetric         = "signal-metric"
	SettledAnnotations    = "annotations"
	SettledResourceHealth = "resource-health"
)

// SettledWindow is one settled window as stored: the reply for [Start, End), encoded by the reader.
type SettledWindow struct {
	Start, End time.Time
	Body       json.RawMessage
}

// SettledStore is the plugin's store of settled reads (the app's database, over HTTP for the datasource).
type SettledStore interface {
	// Settled returns the series' stored windows that start in [from, to).
	Settled(ctx context.Context, key SettledKey, from, to time.Time) ([]SettledWindow, error)
	// Settle stores windows, each whole; one already stored keeps what it has.
	Settle(ctx context.Context, key SettledKey, ws []SettledWindow) error
}

// SettledUser is a source that keeps its settled reads in the plugin's store.
type SettledUser interface {
	SetSettled(s SettledStore)
}

// Slot is one window of a read.
type Slot struct{ Start, End time.Time }

// ReadSettled reads the slots of a series, each as a T. A slot that ended at or before settledBefore is taken from the
// store when it has it; the others (missing, or not settled: the live edge) are read by fetch, one slot per call, at
// most limit at once. fetch says whether its answer is complete (keep): only complete answers of settled slots are
// stored, each whole in one row as soon as its call has succeeded: a read that failed leaves no half-read window, and
// one that was canceled keeps what it got. A failing or missing store costs the source's calls, nothing more. hits is how many slots came from the store.
func ReadSettled[T any](ctx context.Context, store SettledStore, key SettledKey, slots []Slot, settledBefore time.Time, limit int,
	fetch func(ctx context.Context, s Slot) (v T, keep bool, err error)) (out []T, hits int, err error) {
	return ReadSettledRuns(ctx, store, key, slots, settledBefore, limit, 1,
		func(ctx context.Context, run []Slot) ([]T, bool, error) {
			v, keep, err := fetch(ctx, run[0])
			return []T{v}, keep, err
		})
}

// ReadSettledRuns is ReadSettled for a source that can answer a range in one call: the slots that are missing and
// lie next to each other are read together, up to maxRun in a call, by fetch, which answers one T per slot of the run
// (a cold read of a long range is one call, as it was before the store). keep covers the whole run.
func ReadSettledRuns[T any](ctx context.Context, store SettledStore, key SettledKey, slots []Slot, settledBefore time.Time, limit, maxRun int,
	fetch func(ctx context.Context, run []Slot) (v []T, keep bool, err error)) (out []T, hits int, err error) {
	out = make([]T, len(slots))
	have := make([]bool, len(slots))
	lo, hi := time.Time{}, time.Time{}
	for _, s := range slots {
		if s.End.After(settledBefore) {
			continue
		}
		if lo.IsZero() || s.Start.Before(lo) {
			lo = s.Start
		}
		if s.Start.After(hi) {
			hi = s.Start
		}
	}
	if store != nil && !lo.IsZero() {
		if ws, serr := store.Settled(ctx, key, lo, hi.Add(time.Microsecond)); serr == nil {
			// A window is the one asked for only when its end matches too: a series stored with another window size isn't read
			type span struct{ start, end int64 }
			bySpan := make(map[span]json.RawMessage, len(ws))
			for _, w := range ws {
				bySpan[span{w.Start.UnixMicro(), w.End.UnixMicro()}] = w.Body
			}
			for i, s := range slots {
				body, ok := bySpan[span{s.Start.UnixMicro(), s.End.UnixMicro()}]
				if !ok || s.End.After(settledBefore) {
					continue
				}
				var v T
				if json.Unmarshal(body, &v) == nil {
					out[i], have[i] = v, true
					hits++
				}
			}
		}
	}
	// The slots still to read, in runs of neighbors
	type run struct{ first, n int }
	var runs []run
	for i := range slots {
		if have[i] {
			continue
		}
		if k := len(runs) - 1; k >= 0 && runs[k].first+runs[k].n == i && runs[k].n < max(maxRun, 1) {
			runs[k].n++
			continue
		}
		runs = append(runs, run{first: i, n: 1})
	}
	g, gctx := errgroup.WithContext(ctx)
	if limit > 0 {
		g.SetLimit(limit)
	}
	for _, r := range runs {
		g.Go(func() error {
			vs, k, err := fetch(gctx, slots[r.first:r.first+r.n])
			if err != nil {
				return err
			}
			if len(vs) != r.n {
				return fmt.Errorf("healthmodels: a read of %d windows answered %d", r.n, len(vs))
			}
			var ws []SettledWindow
			for j, v := range vs {
				i := r.first + j
				out[i] = v
				if !k || slots[i].End.After(settledBefore) {
					continue
				}
				// A window is stored as soon as the call that read it has succeeded, whole, in one row: a read that is
				// canceled later still leaves what it got, and one that failed leaves no window half read
				if b, err := json.Marshal(v); err == nil {
					ws = append(ws, SettledWindow{Start: slots[i].Start, End: slots[i].End, Body: b})
				}
			}
			if store != nil && len(ws) > 0 {
				sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
				defer cancel()
				_ = store.Settle(sctx, key, ws)
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, 0, err
	}
	return out, hits, nil
}

// AlignedSlots covers [from, to) with slots of size aligned to multiples of size since the epoch, so the same slot
// recurs across reads and is found in the store.
func AlignedSlots(from, to time.Time, size time.Duration) []Slot {
	var out []Slot
	for start := from.Truncate(size); start.Before(to); start = start.Add(size) {
		out = append(out, Slot{Start: start, End: start.Add(size)})
	}
	return out
}
