package alerts

import (
	"sync"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
)

// Views answers the alert queries (alerts, commitments, firedAlerts, openCards) and the acknowledge
// resource. It keeps what they remember between queries: the grace period of sources that aren't ready yet and
// the episodes of the alerts raised from states.
type Views struct {
	*core.Env
	// ready tracks how long sources have been not ready (firedAlerts answers no data only for a grace period)
	ready *core.NotReadyTracker
	once  sync.Once
	// episodes are the open episodes of the alerts raised from states (statealerts.go)
	episodes episodeCache
}

// New is the views over env; ready is the grace period of the sources that aren't ready yet (core.NewNotReadyTracker
// for the datasource's checkInterval; nil: the shortest).
func New(env *core.Env, ready *core.NotReadyTracker) *Views {
	return &Views{Env: env, ready: ready}
}

// Handlers are the query types it answers.
func (d *Views) Handlers() map[string]core.Handler {
	return map[string]core.Handler{
		core.QueryTypeAlerts:          d.alerts,
		core.QueryTypeAlertCount:      d.alertCount,
		core.QueryTypeIncidentCounts:  d.incidentCounts,
		core.QueryTypeCommitments:     d.commitments,
		core.QueryTypeModelObjectives: d.modelObjectives,
		core.QueryTypeFiredAlerts:     d.firedAlerts,
		core.QueryTypeOpenCards:       d.openCards,
		core.QueryTypeUnmatchedAlerts: d.unmatchedAlerts,
	}
}

// notReady is the tracker, one with the shortest grace period for Views made without New.
func (d *Views) notReady() *core.NotReadyTracker {
	d.once.Do(func() {
		if d.ready == nil {
			d.ready = core.NewNotReadyTracker(0)
		}
	})
	return d.ready
}
