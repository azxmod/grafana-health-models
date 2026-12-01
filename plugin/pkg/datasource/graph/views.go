package graph

import "github.com/azxmod/grafana-health-models/pkg/datasource/core"

// Views answers the model's graph and its entities' queries.
type Views struct {
	*core.Env
}

// New is the views over env.
func New(env *core.Env) *Views { return &Views{Env: env} }

// Handlers are the query types it answers.
func (d *Views) Handlers() map[string]core.Handler {
	return map[string]core.Handler{
		core.QueryTypeGraph:                d.graph,
		core.QueryTypeEntities:             d.entities,
		core.QueryTypeEntity:               d.entity,
		core.QueryTypeEntityHeader:         d.entityHeader,
		core.QueryTypeSignals:              d.signals,
		core.QueryTypeDependencies:         d.dependencies,
		core.QueryTypeResourceHealthEvents: d.resourceHealthEvents,
	}
}
