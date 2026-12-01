package azurehm

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// entityHistoryTTL is how long an entity's state history is reused. The commitments table of a model and the
// model rows' objectives read the same histories on every refresh.
const entityHistoryTTL = 60 * time.Second

// entityHistoryCache holds entity state histories by model, entity and range (its ends rounded down to the minute),
// for entityHistoryTTL; concurrent reads of the same key share one set of calls.
type entityHistoryCache struct {
	ttlCache[entityHistoryEntry]
	flight singleflight.Group
}

type entityHistoryEntry struct {
	start, end  string
	transitions []healthmodels.Transition
}

// EntityHistory is the entity's history from the plugin's own record when it covers the range (the copy of Azure's
// transitions the app keeps), else SourceEntityHistory. The record failing is not an error: Azure answers. The record
// is confirmed up to a minute or so before now (the poll): a range that ends later than pollGrace after that gets Azure's tail from a little before it
// (tailOverlap), so the last minutes, an episode's start among them, are never missing.
func (s *Service) EntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	if r := s.recorded; r != nil {
		// The record may reach further back than Azure; a range beyond it is tried from what Azure has, which every
		// recording covers from its first copy on
		tries := []time.Time{from}
		if earliest, _ := clampRange(from, to, s.now()); earliest.After(from) {
			tries = append(tries, earliest)
		}
		for _, f := range tries {
			rec, err := r.RecordedEntityHistory(ctx, modelID, entityName, f, to)
			if err != nil {
				break
			}
			if !rec.OK {
				s.noteRecordedFrom(rec.First, false)
				continue
			}
			s.noteRecordedFrom(rec.First, true)
			if !to.After(rec.Through.Add(pollGrace)) {
				return rec.Start, rec.Transitions, rec.End, nil
			}
			tailFrom := rec.Through.Add(-tailOverlap)
			if tailFrom.After(f) && s.unreachable() {
				return rec.Start, rec.Transitions, rec.End, nil
			}
			if tailFrom.After(f) {
				// A viewer doesn't wait for an Azure that can't be reached: the record answers without its tail
				tctx, cancel := context.WithTimeout(ctx, tailTimeout)
				_, tail, end, err := s.SourceEntityHistory(tctx, modelID, entityName, tailFrom, to)
				cancel()
				if err != nil {
					return rec.Start, rec.Transitions, rec.End, nil
				}
				out := make([]healthmodels.Transition, 0, len(rec.Transitions)+len(tail))
				for _, t := range rec.Transitions {
					if !t.OccurredAt.After(tailFrom) {
						out = append(out, t)
					}
				}
				for _, t := range tail {
					if t.OccurredAt.After(tailFrom) {
						out = append(out, t)
					}
				}
				return rec.Start, out, end, nil
			}
			break // the range lies within the part the record may lack
		}
	}
	// Azure itself: a viewer doesn't wait long for one that can't be reached, nor does each entity wait its turn
	if s.unreachable() {
		return "", nil, "", errUnreachable
	}
	ctx, cancel := context.WithTimeout(ctx, fullReadTimeout)
	defer cancel()
	start, tr, end, err := s.SourceEntityHistory(ctx, modelID, entityName, from, to)
	return start, tr, end, err
}

// pollGrace is how far a range may run past the record's last confirmation and still be answered by it: the poll confirms
// each minute (states are up to one poll old), so only a poll that is late or stopped sends a read to Azure.
const pollGrace = 2 * time.Minute

// fullReadTimeout is how long a view waits for a whole range from Azure (a model not recorded yet, or a record that
// has fallen behind).
const fullReadTimeout = 15 * time.Second

// tailTimeout is how long a view waits for Azure's tail; the record answers without it after that.
const tailTimeout = 5 * time.Second

// tailOverlap is how far before the record's last confirmation Azure's tail starts.
const tailOverlap = 5 * time.Minute

// noteRecordedFrom keeps the earliest start of the record a read found complete (ok) or not: Retention says how far
// back the views have history.
func (s *Service) noteRecordedFrom(first time.Time, ok bool) {
	if !ok || first.IsZero() {
		return
	}
	s.recMu.Lock()
	if s.recordedFrom.IsZero() || first.Before(s.recordedFrom) {
		s.recordedFrom = first
	}
	s.recMu.Unlock()
}

// SetRecordedHistory is where the plugin's own record of the history is read (the app's resource).
func (s *Service) SetRecordedHistory(r healthmodels.RecordedHistory) { s.recorded = r }

// SourceEntityHistory returns the entity's state changes in [from, to], oldest first, plus the state in effect at `from`
// and the state at `to` (readEntityHistory), read from Azure. The answer is reused for 60 s for the same model, entity and range, the
// range's ends rounded down to the minute, and readers asking at once share one set of calls; an error is not kept.
func (s *Service) SourceEntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	now := s.now()
	key := fmt.Sprintf("%s|%s|%d|%d", modelID, entityName, from.Truncate(time.Minute).Unix(), to.Truncate(time.Minute).Unix())
	if e, ok := s.entityHistories.get(key, now); ok {
		return e.start, e.transitions, e.end, nil
	}
	v, err, _ := s.entityHistories.flight.Do(key, func() (any, error) {
		// A shared read must not die with the first caller's request
		start, transitions, end, err := s.readEntityHistory(context.WithoutCancel(ctx), modelID, entityName, from, to)
		if err != nil {
			return nil, err
		}
		e := entityHistoryEntry{start: start, end: end, transitions: transitions}
		s.entityHistories.put(key, e, s.now(), entityHistoryTTL)
		return e, nil
	})
	if err != nil {
		return "", nil, "", err
	}
	e := v.(entityHistoryEntry)
	return e.start, e.transitions, e.end, nil
}
