package core

import (
	"context"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// NestedExpander reads the models for healthmodels.ExpandNested through the datasource's sources.
type NestedExpander struct{ *Env }

func (x NestedExpander) Entities(ctx context.Context, id string) ([]healthmodels.Entity, error) {
	return x.Sources.Entities(ctx, id)
}

func (x NestedExpander) Relationships(ctx context.Context, id string) ([]healthmodels.Relationship, error) {
	return x.Sources.Relationships(ctx, id)
}

func (x NestedExpander) NestedModel(id string, e healthmodels.Entity) (string, string) {
	n := x.Opt().NestedModel(id, e)
	return n.ID, n.Entity
}

func (x NestedExpander) ModelName(id string) string { return x.Sources.ModelName(id) }
