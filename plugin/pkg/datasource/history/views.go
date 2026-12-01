package history

import (
	"context"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
)

// Views answers the history and timeline queries.
type Views struct{ *core.Env }

// New is the views over env.
func New(env *core.Env) *Views { return &Views{env} }

// Handlers are the query types it answers.
func (d *Views) Handlers() map[string]core.Handler {
	return map[string]core.Handler{
		core.QueryTypeSignalHistory:  d.retained(d.signalHistory),
		core.QueryTypeEntityHistory:  d.retained(d.entityHistory),
		core.QueryTypeEntityTimeline: d.retained(d.entityTimeline),
		core.QueryTypeDailyStatus:    d.retained(d.dailyStatus),
		core.QueryTypeSignalTrends:   d.signalTrends,
		core.QueryTypeModelTimeline:  d.retained(d.modelTimeline),
	}
}

// retained is h with the retention notice (markRetention) on its frames.
func (d *Views) retained(h core.Handler) core.Handler {
	return func(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
		frames, err := h(ctx, q, dq)
		if err == nil {
			d.markRetention(frames, q.ModelID, dq.TimeRange.From, dq.TimeRange.To, time.Now())
		}
		return frames, err
	}
}
