package history

import (
	"context"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// withLive tells the timeline's signal row where the signal's live line comes from, for a signal the source charts
// through a datasource of Grafana next to the recorded values (SignalDataQuery.Recorded): meta.custom.live is the
// datasource and query, which the datasource's frontend runs as the viewer and hands to the row as points. A signal
// the source would chart that way but has no datasource for gets meta.custom.liveNote, the line saying how to add
// one. Any other signal's frame is left as it is.
func (d *Views) withLive(ctx context.Context, modelID string, e healthmodels.Entity, s *healthmodels.Signal, f *data.Frame) {
	if s == nil {
		return
	}
	q, err := d.Opt().DataQuery(ctx, modelID, e, *s)
	if err != nil {
		return
	}
	custom := map[string]any{}
	switch {
	case q.Recorded && q.Datasource != nil:
		custom["live"] = map[string]any{"datasource": q.Datasource, "query": q.Query}
	case q.Info != "":
		custom["liveNote"] = q.Info
	default:
		return
	}
	if f.Meta == nil {
		f.Meta = &data.FrameMeta{}
	}
	existing, _ := f.Meta.Custom.(map[string]any)
	for k, v := range existing {
		custom[k] = v
	}
	f.Meta.Custom = custom
}
