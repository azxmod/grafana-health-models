package alerts

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// unmatchedAlerts answers Diagnostics with the alerts still firing that belong to no listed model: a table of Model
// (the model's name as the alert claims it, the last segment of what it names), Entity name, Entity, Fired (ms) and
// Severity. Only sources with healthmodels.AlertMatcher are read; nothing is kept, so a restart loses nothing.
func (d *Views) unmatchedAlerts(ctx context.Context, _ core.Query, _ backend.DataQuery) (data.Frames, error) {
	now := time.Now()
	f := data.NewFrame("unmatchedAlerts",
		data.NewField("Model", nil, []string{}), data.NewField("Entity name", nil, []string{}), data.NewField("Entity", nil, []string{}),
		data.NewField("Fired", nil, []int64{}), data.NewField("Severity", nil, []string{}))
	for _, src := range d.Opt().Sources {
		m, ok := src.(healthmodels.AlertMatcher)
		if !ok {
			continue
		}
		readCtx, cancel := core.LiveReadContext(ctx)
		list, err := m.UnmatchedAlerts(readCtx, healthmodels.LookBack(src, now))
		cancel()
		if err != nil {
			return nil, err
		}
		for _, a := range list {
			f.AppendRow(healthmodels.ModelName(a.ModelID), a.EntityName, a.Entity, a.Fired.UnixMilli(), a.Severity)
		}
	}
	return data.Frames{f}, nil
}
