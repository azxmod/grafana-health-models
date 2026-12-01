package datasource

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/alerts"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/graph"
	"github.com/azxmod/grafana-health-models/pkg/datasource/history"
	"github.com/azxmod/grafana-health-models/pkg/datasource/record"
	"github.com/azxmod/grafana-health-models/pkg/datasource/signalchart"
	"github.com/azxmod/grafana-health-models/pkg/datasource/status"
)

// Every query type is answered by exactly one view.
func TestEveryQueryTypeHasOneView(t *testing.T) {
	env := &core.Env{}
	seen := map[string]int{}
	for _, hs := range []map[string]core.Handler{graph.New(env).Handlers(), history.New(env).Handlers(),
		signalchart.New(env).Handlers(), record.New(env).Handlers(), alerts.New(env, nil).Handlers(), status.New(env).Handlers()} {
		for qt := range hs {
			seen[qt]++
		}
	}
	for _, qt := range []string{core.QueryTypeSignalHistory, core.QueryTypeSignalData, core.QueryTypeEntityHistory, core.QueryTypeEntityTimeline,
		core.QueryTypeSignalTrends, core.QueryTypeGraph, core.QueryTypeEntities, core.QueryTypeEntity, core.QueryTypeSignals,
		core.QueryTypeDependencies, core.QueryTypeAlerts, core.QueryTypeAlertCount, core.QueryTypeCommitments, core.QueryTypeFiredAlerts,
		core.QueryTypeOpenCards, core.QueryTypeModelTimeline, core.QueryTypeDailyStatus, core.QueryTypeAnnotations, core.QueryTypeResourceHealthEvents,
		core.QueryTypeModelStatus, core.QueryTypeModelSources, core.QueryTypeModelObjectives, core.QueryTypeModelList, core.QueryTypeEntityList,
		core.QueryTypeSignalList, core.QueryTypeDependencyList, core.QueryTypeMaintenanceWindows,
		core.QueryTypeRecordModels, core.QueryTypeRecordEntities, core.QueryTypeRecordHistory,
		core.QueryTypeEntityHeader, core.QueryTypeIncidentCounts, core.QueryTypeIncidentRegions, core.QueryTypeModelFeatures, core.QueryTypeNestedRoot, core.QueryTypeSourceReads, core.QueryTypeSignalErrors, core.QueryTypeUnmatchedAlerts} {
		if seen[qt] != 1 {
			t.Errorf("%s: answered by %d views, want 1", qt, seen[qt])
		}
		delete(seen, qt)
	}
	if len(seen) > 0 {
		t.Errorf("query types without a constant: %v", seen)
	}
	if n := len(ds(core.Env{}).handlers); n != 38 {
		t.Errorf("the datasource has %d handlers, want 38", n)
	}
}
