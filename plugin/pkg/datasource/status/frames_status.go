package status

import (
	"encoding/json"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// modelStatusRow is one model of the modelStatus query.
type modelStatusRow struct {
	model                   healthmodels.Model
	tenantName              string // Azure's name for the model's tenant, "" when not known
	commitments, withAlerts int64
	state                   string // the root entity's; "" with err
	failing                 int64  // signals with an error (a query that failed)
	activeAlerts            *int64 // nil when the model's source has no alerts or they couldn't be read
	err                     string
	// alertsSource is who raises the model's alerts (healthmodels.AlertFromAzure or AlertFromGrafana; custom models
	// are always Grafana's), "" for a source without alerts or when the app's settings couldn't be read.
	alertsSource string
	// alertsChoice: the model's source lets it choose its alerts source (healthmodels.HasAlertsChoice)
	alertsChoice bool
	// fromStates: an Azure Monitor health model set to Grafana alerts, whose active alerts are stateAlerts, the
	// entities Degraded or Unhealthy now
	fromStates  bool
	stateAlerts int64
	// windows are the maintenance windows active now; windowEnd when the last of them ends, windowModel: one is on
	// the model
	windows     int64
	windowEnd   time.Time
	windowModel bool
	// notifications is the model's setting as the alert rule applies it
	notifications bool
	// readAt is when the model's source last read it with a poll (healthmodels.Polled); zero without one
	readAt time.Time
	// usedBy are the models that reference the model (references.Index.Referrers), as JSON for the page; main: no model
	// does, which is only known with a complete index
	usedBy []references.Referrer
	main   bool
}

// modelStatusFrame is the modelStatus query's table: Model, id, Type (the source's label), Commitments, Entities with alerts, Error when the model's entities couldn't be read, State (the
// model's, its root entity's; "" with an error) and Active alerts (null when its source has no alerts or they
// couldn't be read) and Failing signals (how many of its signals have an error, so a broken query isn't hidden behind a
// Healthy state) and Alerts source (azure or grafana: who raises its alerts; "" for a source without alerts) and Alerts choice (whether the model can choose it), the maintenance windows, and the model's Notifications, and Read at (ms: when the source's poll last read it, 0 without one) and Tenant (the tenant key, "default" for a model without one) and Scope label and Scope (what its source says of where it lives: "Subscription" and the ID for an Azure model) and Nested in (how many models it is nested in), Main (none does; false while the references aren't all known, meta.custom.referencesComplete) and Nested in names (JSON: the referencing models, their names and the entities that nest it). Whether a model is notified follows from these, so the page
// decides it.
func modelStatusFrame(rows []modelStatusRow) *data.Frame {
	f := data.NewFrame("modelStatus",
		data.NewField("Model", nil, []string{}), data.NewField("id", nil, []string{}), data.NewField("Type", nil, []string{}),
		data.NewField("Commitments", nil, []int64{}), data.NewField("Entities with alerts", nil, []int64{}),
		data.NewField("Error", nil, []string{}), data.NewField("State", nil, []string{}),
		data.NewField("Active alerts", nil, []*int64{}), data.NewField("Failing signals", nil, []int64{}),
		data.NewField("Alerts source", nil, []string{}), data.NewField("Alerts choice", nil, []bool{}),
		data.NewField("Maintenance windows", nil, []int64{}), data.NewField("Maintenance until", nil, []int64{}),
		data.NewField("Maintenance model", nil, []bool{}),
		data.NewField("Notifications", nil, []bool{}), data.NewField("Read at", nil, []int64{}),
		data.NewField("Tenant", nil, []string{}), data.NewField("Scope label", nil, []string{}), data.NewField("Scope", nil, []string{}),
		data.NewField("Tenant name", nil, []string{}),
		data.NewField("Nested in", nil, []int64{}), data.NewField("Main", nil, []bool{}), data.NewField("Nested in names", nil, []string{}))
	for _, r := range rows {
		f.AppendRow(r.model.Name, r.model.ID, r.model.Type, r.commitments, r.withAlerts,
			r.err, r.state, r.activeAlerts, r.failing, r.alertsSource, r.alertsChoice,
			r.windows, r.windowEnd.UnixMilli()*btoi(r.windows > 0), r.windowModel, r.notifications, r.readAt.UnixMilli()*btoi(!r.readAt.IsZero()), r.model.TenantOf(), r.model.ScopeLabel, r.model.Scope, r.tenantName,
			int64(len(r.usedBy)), r.main, usedByJSON(r.usedBy))
	}
	return f
}

// usedByJSON is the referencing models as the page reads them.
func usedByJSON(r []references.Referrer) string {
	if len(r) == 0 {
		return ""
	}
	b, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return string(b)
}
