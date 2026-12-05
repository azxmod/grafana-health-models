package teamsettings

import (
	"context"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// testModel is the model the team's test card shows (HandleTest): the team's default model, else the first model it
// owns, else the first it acts on, else the first it follows, in the order the sources list them. Only a listed model
// counts (a deleted one has no graph). Zero: the team has none, or the model list can't be read.
func (a *API) testModel(ctx context.Context, team string) notify.TestModel {
	if a.Lists == nil {
		return notify.TestModel{}
	}
	frames, err := a.Lists.ModelLists(ctx, map[string]any{"queryType": "modelList"})
	if err != nil {
		return notify.TestModel{}
	}
	var listed []notify.TestModel
	// policy: a partial list is used as it is (every row, an ID twice too)
	for _, r := range dsroute.ReadModelList(frames).Rows {
		listed = append(listed, notify.TestModel{ID: r.ID, Name: r.Name})
	}
	return pickTestModel(a.Ops.Get(), team, listed)
}

// pickTestModel is the first of the listed models in the order the test card prefers: the team's default model, else
// the models it owns, acts on and follows, each in the listing's order.
func pickTestModel(ops operations.Ops, team string, listed []notify.TestModel) notify.TestModel {
	for _, def := range ops.Teams[team].DefaultModels {
		for _, m := range listed {
			if strings.EqualFold(m.ID, strings.TrimSpace(def)) {
				return m
			}
		}
	}
	tiers := []func(m operations.Model) bool{
		func(m operations.Model) bool { return m.Owner == team },
		func(m operations.Model) bool { return m.Subscriptions[team].Kind == ownership.KindAssigned },
		func(m operations.Model) bool { return m.Subscriptions[team].Kind == ownership.KindFollowing },
	}
	for _, in := range tiers {
		for _, m := range listed {
			if mm, ok := ops.Models[ids.ModelKey(m.ID)]; ok && in(mm) {
				return m
			}
		}
	}
	return notify.TestModel{}
}
