package graph

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// StatePoint is a state the entity had from At on.
type StatePoint struct {
	At    time.Time
	State string
}

// ReadEntityHistory is the entity's states from since to now, as the datasource's entityHistory query answers: its state
// at since, each state it changed to and its state at now. An answer without the history frame is an error (the history
// can't be told), not an empty list.
func ReadEntityHistory(ctx context.Context, q Querier, modelID, entity string, since, now time.Time) ([]StatePoint, error) {
	list, err := q.QueryFramesBetween(ctx, map[string]any{"queryType": "entityHistory", "modelId": modelID, "entity": entity},
		strconv.FormatInt(since.UnixMilli(), 10), strconv.FormatInt(now.UnixMilli(), 10))
	if err != nil {
		return nil, fmt.Errorf("entity history query: %w", err)
	}
	for _, f := range list {
		if col, ok := f.Cols["State"]; ok {
			points := make([]StatePoint, len(col))
			for i := range col {
				points[i].State = f.Str("State", i)
				if ms, ok := f.Num("Time", i); ok {
					points[i].At = time.UnixMilli(int64(ms))
				}
			}
			return points, nil
		}
	}
	return nil, fmt.Errorf("entity history query: no history in the answer")
}

// ReadEntityStates is the states of ReadEntityHistory without their times.
func ReadEntityStates(ctx context.Context, q Querier, modelID, entity string, since, now time.Time) ([]string, error) {
	points, err := ReadEntityHistory(ctx, q, modelID, entity, since, now)
	if err != nil {
		return nil, err
	}
	states := make([]string, len(points))
	for i, p := range points {
		states[i] = p.State
	}
	return states, nil
}

// RecoveredAt is when the entity recovered for good: the start of the last Healthy run of the history that began after
// since and lasts to its end (an earlier recovery that failed again is not it). ok is false when the history doesn't end
// Healthy or the run began at since (the entity was Healthy before the incident: nothing says when it recovered).
func RecoveredAt(points []StatePoint, since time.Time) (at time.Time, ok bool) {
	i := len(points) - 1
	if i < 0 || points[i].State != "Healthy" {
		return time.Time{}, false
	}
	for i > 0 && points[i-1].State == "Healthy" {
		i--
	}
	if !points[i].At.After(since) {
		return time.Time{}, false
	}
	return points[i].At, true
}
