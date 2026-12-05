package status

import (
	"context"
	"errors"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// nestedRoot is the root state of the models of the query's Source that its ModelName (case-insensitively) or its
// ModelID names: one row each (Model, id, Type: the source's label, State, Error), none when the source lists no such
// model. It reads the source's model list and each match's root entity, which a source with a poll answers from its
// snapshot, and nothing else: no alerts, tenants or other models (modelStatus).
func (d *Views) nestedRoot(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	if q.ModelName == "" && q.ModelID == "" {
		return nil, errors.New("nestedRoot needs modelName or modelId")
	}
	srcs, err := d.SourceNamed(q.Source)
	if err != nil {
		return nil, err
	}
	models, err := srcs.Models(ctx)
	if err != nil {
		return nil, err
	}
	label := healthmodels.SourceType(srcs[0])
	var names, ids, types, states, errs []string
	seen := map[string]bool{}
	for _, m := range models {
		byID := q.ModelID != "" && strings.EqualFold(m.ID, q.ModelID)
		byName := q.ModelID == "" && strings.EqualFold(m.Name, q.ModelName)
		if (!byID && !byName) || seen[strings.ToLower(m.ID)] {
			continue
		}
		seen[strings.ToLower(m.ID)] = true
		state, msg := "", ""
		if e, err := srcs.Entity(ctx, m.ID, srcs.ModelName(m.ID)); err != nil {
			msg = err.Error()
		} else {
			state = e.Properties.HealthState
		}
		names, ids, types, states, errs = append(names, m.Name), append(ids, m.ID), append(types, label), append(states, state), append(errs, msg)
	}
	return data.Frames{data.NewFrame("nestedRoot", data.NewField("Model", nil, names), data.NewField("id", nil, ids),
		data.NewField("Type", nil, types), data.NewField("State", nil, states), data.NewField("Error", nil, errs))}, nil
}
