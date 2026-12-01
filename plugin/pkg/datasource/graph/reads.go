package graph

import (
	"context"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// modelReads reads each model's entities and relationships once for one graph query: what healthmodels.ExpandNested
// reads is what the expanded cards' shape (pure nesting entities, roots) and the folded cards' faces are made from, so a
// nested model costs one read however many cards ask for it. It is an healthmodels.Expander.
type modelReads struct {
	d *Views
	m map[string]*modelRead
}

// modelRead is one model as read: its entities and relationships (err when either failed), its root and the entities that
// have a child.
type modelRead struct {
	entities []healthmodels.Entity
	rels     []healthmodels.Relationship
	err      error
	root     string
	hasChild map[string]bool
}

func newReads(d *Views) *modelReads { return &modelReads{d: d, m: map[string]*modelRead{}} }

// get reads the model (the first ask decides how: a later one gets the same).
func (r *modelReads) get(ctx context.Context, id string) *modelRead {
	if m, ok := r.m[id]; ok {
		return m
	}
	m := &modelRead{}
	if m.entities, m.err = r.d.Sources.Entities(ctx, id); m.err == nil {
		m.rels, m.err = r.d.Sources.Relationships(ctx, id)
	}
	if m.err == nil {
		m.root = healthmodels.RootEntity(m.entities, m.rels, r.d.Sources.ModelName(id))
		m.hasChild = childSet(m.rels)
	}
	r.m[id] = m
	return m
}

func (r *modelReads) Entities(ctx context.Context, id string) ([]healthmodels.Entity, error) {
	m := r.get(ctx, id)
	return m.entities, m.err
}

func (r *modelReads) Relationships(ctx context.Context, id string) ([]healthmodels.Relationship, error) {
	m := r.get(ctx, id)
	return m.rels, m.err
}

func (r *modelReads) NestedModel(id string, e healthmodels.Entity) (string, string) {
	return core.NestedExpander{Env: r.d.Env}.NestedModel(id, e)
}

func (r *modelReads) ModelName(id string) string { return r.d.Sources.ModelName(id) }
