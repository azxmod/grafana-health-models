package status

import (
	"cmp"
	"context"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
)

// signalErrors is a row per signal (and Resource Health signal) of every model's entities that has an error, from the
// sources' own entity lists (the poll's snapshots for Azure): Model (ID), Entity (name), Label, Signal (as shown),
// Name (its own), Error, ReportedAt (when the source last evaluated it; null without one) and State (the entity's).
// For Diagnostics. A model that can't be read has no rows.
func (d *Views) signalErrors(ctx context.Context, _ core.Query, _ backend.DataQuery) (data.Frames, error) {
	list, _, _, err := d.ListModelsBySource(ctx)
	if err != nil {
		return nil, err
	}
	var model, entity, label, shown, own, text, state []string
	var at []*time.Time
	for _, m := range list {
		entities, err := d.Sources.Entities(ctx, m.ID)
		if err != nil {
			continue
		}
		for _, e := range entities {
			g := e.Properties.SignalGroups
			add := func(display, name, msg string, reported time.Time) {
				model, entity, label = append(model, m.ID), append(entity, e.Name), append(label, core.DisplayName(e))
				shown, own, text = append(shown, display), append(own, name), append(text, msg)
				state, at = append(state, cmp.Or(e.Properties.HealthState, "Unknown")), append(at, core.OptTime(reported))
			}
			for _, s := range g.AllSignals() {
				if s.Status.Error != "" {
					add(cmp.Or(s.DisplayName, s.Name), s.Name, s.Status.Error, s.Status.ReportedAt)
				}
			}
			if rh := g.ResourceHealthSignal(); rh != nil && rh.Status.Error != "" {
				add("Resource health", rh.SignalName, rh.Status.Error, rh.Status.ReportedAt)
			}
		}
	}
	return data.Frames{data.NewFrame("signalErrors", data.NewField("Model", nil, core.OrEmpty(model)), data.NewField("Entity", nil, core.OrEmpty(entity)),
		data.NewField("Label", nil, core.OrEmpty(label)), data.NewField("Signal", nil, core.OrEmpty(shown)), data.NewField("Name", nil, core.OrEmpty(own)),
		data.NewField("Error", nil, core.OrEmpty(text)), data.NewField("ReportedAt", nil, at), data.NewField("State", nil, core.OrEmpty(state)))}, nil
}
