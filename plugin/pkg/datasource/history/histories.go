package history

import (
	"cmp"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"golang.org/x/sync/errgroup"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// signalRow is one signal of the timeline: its name, the label shown and an icon for the drawer (timelineRow).
type signalRow struct{ name, label, icon string }

// signalStartSnap is how far after the range start a signal's first point may be and still be drawn from the start.
const signalStartSnap = 30 * time.Minute

// signalHistories fetches the downsampled history of several signals, two at a time. A signal whose
// history can't be read gets nil and is named in the returned notice instead of failing the query.
func (d *Views) signalHistories(ctx context.Context, q core.Query, dq backend.DataQuery, rows []signalRow, agg states.Aggregation) ([][]healthmodels.SignalPoint, *data.FrameMeta, error) {
	from, to := dq.TimeRange.From, dq.TimeRange.To
	out := make([][]healthmodels.SignalPoint, len(rows))
	var mu sync.Mutex
	var failed []string
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(2) // each signal already fetches several history windows in parallel
	for i, r := range rows {
		g.Go(func() error {
			points, _, err := d.Sources.SignalHistory(gctx, q.ModelID, q.Entity, r.name, from, to)
			if err != nil {
				if gctx.Err() != nil {
					return err
				}
				mu.Lock()
				failed = append(failed, r.label)
				mu.Unlock()
				return nil
			}
			bucket := states.BucketSize(from, to, dq.Interval, dq.MaxDataPoints, len(points))
			out[i] = states.Downsample(points, bucket, agg)
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, nil, err
	}
	if len(failed) == 0 {
		return out, nil, nil
	}
	return out, &data.FrameMeta{Notices: []data.Notice{{Severity: data.NoticeSeverityWarning,
		Text: fmt.Sprintf("Signal history could not be read for: %v", failed)}}}, nil
}

// childHistories reads each child's state history as a step series from `from`. A child whose history
// can't be read gets nil and is named in failed instead of failing the query.
func (d *Views) childHistories(ctx context.Context, q core.Query, children []healthmodels.Entity, from, to time.Time) ([][]healthmodels.SignalPoint, []string, error) {
	out := make([][]healthmodels.SignalPoint, len(children))
	var mu sync.Mutex
	var failed []string
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i, c := range children {
		g.Go(func() error {
			start, transitions, _, err := d.Sources.EntityHistory(gctx, q.ModelID, c.Name, from, to)
			if err != nil {
				if gctx.Err() != nil {
					return err
				}
				mu.Lock()
				failed = append(failed, core.DisplayName(c))
				mu.Unlock()
				return nil
			}
			points := []healthmodels.SignalPoint{{OccurredAt: from, HealthState: cmp.Or(start, "Unknown")}}
			for _, t := range transitions {
				points = append(points, healthmodels.SignalPoint{OccurredAt: t.OccurredAt, HealthState: t.NewState})
			}
			out[i] = points
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, nil, err
	}
	return out, failed, nil
}
