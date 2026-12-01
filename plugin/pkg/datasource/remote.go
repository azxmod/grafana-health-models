package datasource

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// remote gives the custom source the history of the models of other sources that its entities nest (nests.source):
// the root's changes through the owning source (its recorded copy, not the source's API). Which model an entity
// stands for is the app's evaluator's to find, so the state and the graph agree.
type remote struct{ sources func() healthmodels.Sources }

var _ custom.Remote = remote{}

func (r remote) RootHistory(ctx context.Context, modelID string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	srcs := r.sources()
	return srcs.EntityHistory(ctx, modelID, srcs.ModelName(modelID), from, to)
}
