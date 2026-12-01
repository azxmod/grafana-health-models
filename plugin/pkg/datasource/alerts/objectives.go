package alerts

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"golang.org/x/sync/errgroup"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
)

// objectivesConcurrency is how many models are read at a time; each reads the history of its commitments (core
// StateTimes, 4 at a time), so at most 16 history reads are in flight.
const objectivesConcurrency = 4

// objectiveCounts is one model's commitments by the outcome of their health objective.
type objectiveCounts struct{ met, missed, notMeasured int64 }

// modelObjectives counts, for every visible model, the commitments that met their health objective over the time
// range, missed it, or could not be measured (no objective, no known state, or a history that could not be read):
// columns id, Commitments met, Commitments missed, Commitments not measured. A model whose entities can't be read is
// left out with a notice; a model without commitments counts zeros.
func (d *Views) modelObjectives(ctx context.Context, _ core.Query, dq backend.DataQuery) (data.Frames, error) {
	list, _, err := d.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	counts := make([]*objectiveCounts, len(list))
	var mu sync.Mutex
	var notices []data.Notice
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(objectivesConcurrency)
	for i, m := range list {
		g.Go(func() error {
			q := core.Query{QueryType: core.QueryTypeCommitments, ModelID: m.ID}
			commitments, err := d.commitmentEntities(gctx, q)
			if err != nil {
				if gctx.Err() != nil {
					return err
				}
				mu.Lock()
				notices = append(notices, data.Notice{Severity: data.NoticeSeverityWarning,
					Text: fmt.Sprintf("Commitments of %s could not be read: %v", m.Name, err)})
				mu.Unlock()
				return nil
			}
			c := &objectiveCounts{}
			counts[i] = c
			if len(commitments) == 0 {
				return nil
			}
			times, _, err := d.StateTimes(gctx, q, commitments, dq.TimeRange.From, dq.TimeRange.To, d.ObjectiveGaps(gctx, q.ModelID, dq.TimeRange.From, dq.TimeRange.To))
			if err != nil {
				return err
			}
			for _, e := range commitments {
				var achieved *float64
				if st, ok := times[e.Name]; ok {
					if a, ok := st.Achieved(); ok {
						achieved = &a
					}
				}
				switch objectiveOf(e, achieved) {
				case "Met":
					c.met++
				case "Missed":
					c.missed++
				default:
					c.notMeasured++
				}
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	f := data.NewFrame("modelObjectives",
		data.NewField("id", nil, []string{}),
		data.NewField("Commitments met", nil, []int64{}),
		data.NewField("Commitments missed", nil, []int64{}),
		data.NewField("Commitments not measured", nil, []int64{}))
	for i, m := range list {
		if counts[i] != nil {
			f.AppendRow(m.ID, counts[i].met, counts[i].missed, counts[i].notMeasured)
		}
	}
	if len(notices) > 0 {
		slices.SortFunc(notices, func(a, b data.Notice) int { return strings.Compare(a.Text, b.Text) })
		f.Meta = &data.FrameMeta{Notices: notices}
	}
	return data.Frames{f}, nil
}
