package status

import (
	"context"
	"slices"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
)

// maintenanceWindows is the model's maintenance windows from the app, active ones first, then upcoming by start, then
// past ones newest first, for the pages that list them (one row per window: scope is its targets in a line, detail
// one line per target; docs/notifications/maintenance.md). The time range
// doesn't narrow it: the app keeps the ended windows 30 days. Without the app's answer the frame is empty.
func (d *Views) maintenanceWindows(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	// Only a model this datasource serves: the app's list is every model's, and a blank ID must not ask for it
	var list []maintenance.Window
	if q.ModelID != "" && d.Sources.Owns(q.ModelID) {
		list = slices.Clone(d.ModelWindows(ctx, q.ModelID))
	}
	now := time.Now()
	rank := map[string]int{"active": 0, "upcoming": 1, "past": 2}
	slices.SortStableFunc(list, func(a, b maintenance.Window) int {
		sa, sb := a.Status(now), b.Status(now)
		if sa != sb {
			return rank[sa] - rank[sb]
		}
		if sa == "past" {
			return b.End.Compare(a.End)
		}
		return a.Start.Compare(b.Start)
	})
	n := len(list)
	statuses, scopes, details := make([]string, n), make([]string, n), make([]string, n)
	starts, ends := make([]time.Time, n), make([]time.Time, n)
	reasons, bys, names := make([]string, n), make([]string, n), make([]string, n)
	for i, w := range list {
		statuses[i], scopes[i], details[i], starts[i], ends[i] = w.Status(now), w.Summary(), w.Detail(), w.Start, w.End
		reasons[i], bys[i], names[i] = w.Reason, w.By, w.Name
	}
	return data.Frames{data.NewFrame("maintenanceWindows",
		data.NewField("status", nil, statuses),
		data.NewField("name", nil, names),
		data.NewField("scope", nil, scopes),
		data.NewField("detail", nil, details),
		data.NewField("start", nil, starts),
		data.NewField("end", nil, ends),
		data.NewField("reason", nil, reasons),
		data.NewField("by", nil, bys),
	)}, nil
}
