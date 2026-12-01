package azurehm

import (
	"cmp"
	"context"
	"sort"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/cloudhealth/armcloudhealth"
	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// SignalHistory returns every point of a signal in [from, to], oldest first.
// The range is split into aligned windows that are fetched concurrently, each following
// nextMarker; windows that settled are kept in the plugin's store (healthmodels.ReadSettled).
func (s *Service) SignalHistory(ctx context.Context, modelID, entityName, signalName string, from, to time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	var stats healthmodels.Stats
	if err := ValidateModelID(modelID); err != nil {
		return nil, stats, err
	}
	if err := ValidateName("entity", entityName); err != nil {
		return nil, stats, err
	}
	if err := ValidateName("signal", signalName); err != nil {
		return nil, stats, err
	}
	now := s.now()
	from, to = clampRange(from, to, now)
	if !from.Before(to) {
		return nil, stats, nil
	}

	slots := healthmodels.AlignedSlots(from, to, s.Window)
	stats.Windows = len(slots)
	key := healthmodels.SettledKey{Source: sourceName, Model: modelID, Entity: entityName, Signal: signalName, Kind: healthmodels.SettledSignalHistory}
	// A window that ended more than Settle ago is taken from the plugin's store when it has it, and stored once the whole
	// read has succeeded; the live edge is always read
	reads, hits, err := healthmodels.ReadSettled(ctx, s.settled, key, slots, now.Add(-s.Settle), s.Concurrency,
		func(ctx context.Context, w healthmodels.Slot) (windowRead, bool, error) {
			// Aligned windows can start before the retention limit or end in the future.
			start, end := clampRange(w.Start, w.End, now)
			pts, n, trunc, err := s.fetchSignalWindow(ctx, modelID, entityName, signalName, start, end)
			return windowRead{Points: pts, Pages: n, Truncated: trunc}, !trunc, err
		})
	if err != nil {
		return nil, stats, err
	}
	stats.CacheHits = hits

	var all []healthmodels.SignalPoint
	for _, r := range reads {
		stats.Pages += r.Pages
		stats.Truncated = stats.Truncated || r.Truncated
		for _, p := range r.Points {
			if !p.OccurredAt.Before(from) && !p.OccurredAt.After(to) {
				all = append(all, p)
			}
		}
	}
	sort.Slice(all, func(a, b int) bool { return all[a].OccurredAt.Before(all[b].OccurredAt) })
	all = dedupe(all)
	if len(all) > 0 {
		stats.FirstPoint = all[0].OccurredAt
	}
	return all, stats, nil
}

// windowRead is one window of a signal's history as it is read and stored; what was paged (Pages) is not stored.
type windowRead struct {
	Points    []healthmodels.SignalPoint
	Pages     int  `json:"-"`
	Truncated bool `json:"-"`
}

// fetchSignalWindow pages through one window. The first request carries the time range;
// follow-ups carry only the signal name and the marker, as the API requires.
func (s *Service) fetchSignalWindow(ctx context.Context, modelID, entityName, signalName string, start, end time.Time) ([]healthmodels.SignalPoint, int, bool, error) {
	m, err := parseModelID(modelID)
	if err != nil {
		return nil, 0, false, err
	}
	client, err := s.entityClient(m)
	if err != nil {
		return nil, 0, false, err
	}
	top := int32(s.pageSize())
	req := armcloudhealth.SignalHistoryRequest{SignalName: &signalName, StartAt: &start, EndAt: &end, Top: &top}
	var points []healthmodels.SignalPoint
	for page := 1; ; page++ {
		resp, err := client.GetSignalHistory(ctx, m.group, m.name, entityName, req, nil)
		if err != nil {
			return nil, page, false, azure.SDKError(err)
		}
		for _, p := range resp.History {
			points = append(points, healthmodels.SignalPoint{OccurredAt: when(p.OccurredAt), HealthState: str(p.HealthState), Value: p.Value})
		}
		marker := plain(resp.NextMarker)
		if marker == "" {
			return points, page, false, nil
		}
		if page >= maxPagesPerWindow {
			return points, page, true, nil
		}
		req = armcloudhealth.SignalHistoryRequest{SignalName: &signalName, NextMarker: &marker}
	}
}

// readEntityHistory returns the entity's state changes in [from, to], oldest first, plus the state
// in effect at `from` and the state at `to`, so a state timeline always spans the whole range.
// Transitions are sparse, so the range is paged sequentially.
func (s *Service) readEntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (startState string, transitions []healthmodels.Transition, endState string, err error) {
	if err = ValidateModelID(modelID); err != nil {
		return
	}
	if err = ValidateName("entity", entityName); err != nil {
		return
	}
	from, to = clampRange(from, to, s.now())
	if !from.Before(to) {
		from = to.Add(-time.Minute)
	}
	m, err := parseModelID(modelID)
	if err != nil {
		return
	}
	client, err := s.entityClient(m)
	if err != nil {
		return
	}
	top := int32(s.pageSize())
	req := armcloudhealth.EntityHistoryRequest{StartAt: &from, EndAt: &to, Top: &top}
	for page := 1; page <= maxPagesPerWindow; page++ {
		var resp armcloudhealth.EntitiesClientGetHistoryResponse
		if resp, err = client.GetHistory(ctx, m.group, m.name, entityName, req, nil); err != nil {
			err = azure.SDKError(err)
			return
		}
		for _, t := range resp.History {
			transitions = append(transitions, healthmodels.Transition{OccurredAt: when(t.OccurredAt), PreviousState: str(t.PreviousState), NewState: str(t.NewState), Reason: plain(t.Reason)})
		}
		marker := plain(resp.NextMarker)
		if marker == "" {
			break
		}
		req = armcloudhealth.EntityHistoryRequest{NextMarker: &marker}
	}
	sort.Slice(transitions, func(a, b int) bool { return transitions[a].OccurredAt.Before(transitions[b].OccurredAt) })

	// The API can also return the last change before startAt: it sets the state at the range start.
	before := ""
	inRange := transitions[:0]
	for _, t := range transitions {
		switch {
		case t.OccurredAt.Before(from):
			before = t.NewState
		case !t.OccurredAt.After(to):
			inRange = append(inRange, t)
		}
	}
	transitions = inRange
	if len(transitions) > 0 {
		return cmp.Or(before, transitions[0].PreviousState), transitions, transitions[len(transitions)-1].NewState, nil
	}
	if before != "" {
		return before, nil, before, nil
	}
	// No change in range: the current state held for the whole range.
	e, err := s.Entity(ctx, modelID, entityName)
	if err != nil {
		return
	}
	return e.Properties.HealthState, nil, e.Properties.HealthState, nil
}

// clampRange limits a range to what the API accepts: not in the future, and no older than the
// history retention (startAt more than 30 days back is rejected with InvalidStartAt).
func clampRange(from, to, now time.Time) (time.Time, time.Time) {
	if earliest := now.Add(-Retention).Add(retentionMargin); from.Before(earliest) {
		from = earliest
	}
	if to.After(now) {
		to = now
	}
	return from, to
}

func dedupe(points []healthmodels.SignalPoint) []healthmodels.SignalPoint {
	out := points[:0]
	for i, p := range points {
		if i > 0 && p.OccurredAt.Equal(points[i-1].OccurredAt) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// pageSize is PageSize, or the API's maximum when it isn't set (a Service not made by NewService).
func (s *Service) pageSize() int {
	if s.PageSize <= 0 || s.PageSize > maxPageSize {
		return maxPageSize
	}
	return s.PageSize
}
