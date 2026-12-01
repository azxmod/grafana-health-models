package status

import "github.com/azxmod/grafana-health-models/pkg/datasource/core"

// Views answers the model status, the annotations and the variable queries.
type Views struct {
	*core.Env
}

// New is the views over env.
func New(env *core.Env) *Views { return &Views{Env: env} }

// Handlers are the query types it answers.
func (d *Views) Handlers() map[string]core.Handler {
	return map[string]core.Handler{
		core.QueryTypeAnnotations:        d.annotations,
		core.QueryTypeIncidentRegions:    d.incidentRegions,
		core.QueryTypeModelFeatures:      d.modelFeatures,
		core.QueryTypeModelStatus:        d.modelStatus,
		core.QueryTypeModelSources:       d.modelSources,
		core.QueryTypeSourceReads:        d.sourceReads,
		core.QueryTypeSignalErrors:       d.signalErrors,
		core.QueryTypeNestedRoot:         d.nestedRoot,
		core.QueryTypeMaintenanceWindows: d.maintenanceWindows,
		core.QueryTypeModelList:          d.modelList,
		core.QueryTypeEntityList:         d.entityList,
		core.QueryTypeSignalList:         d.signalList,
		core.QueryTypeDependencyList:     d.dependencyList,
	}
}
