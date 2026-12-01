package states

import (
	"fmt"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// StateAlerts are the alerts the entities' health states raise: one for every entity that is Degraded or Unhealthy
// now and defines an alert for that state (healthmodels.AlertFor; an entity without alerts raises none), raised by the
// change that put it in that state (changed gives its time), so a change from Degraded to
// Unhealthy is a new alert. Such an alert is not an Azure one (NoSourceLinks), whatever the model's source: it has
// no portal links and nothing to acknowledge. kind is the model's kind (healthmodels.ModelKind*); idPrefix starts its
// ID (see StateAlert). describe gives each alert's description (Cause, SignalIssues). changed may return the zero time when it doesn't know; the alert then has no start.
func StateAlerts(kind, idPrefix string, m healthmodels.Model, entities []healthmodels.Entity, changed func(healthmodels.Entity) (time.Time, error), describe func(healthmodels.Entity) string) ([]healthmodels.Alert, error) {
	var out []healthmodels.Alert
	for _, e := range entities {
		state := e.Properties.HealthState
		if healthmodels.AlertFor(e, state) == nil {
			continue
		}
		at, err := changed(e)
		if err != nil {
			return nil, err
		}
		out = append(out, StateAlert(kind, idPrefix, m, e, state, at, describe(e)))
	}
	healthmodels.SortAlerts(out)
	return out, nil
}

// StateAlert is the alert the change of the entity to state raised, with the severity the entity defines for that state
// (healthmodels.AlertFor; the caller has checked that it defines one). Its ID is
// <idPrefix>/alerts/<entity>/<state>/<epoch ms>, unique per change; SourceCreatedID has Azure's shape
// ("<model>-<kind>_<entity>_<state>_<epoch ms>") so the state can be read from it.
func StateAlert(kind, idPrefix string, m healthmodels.Model, e healthmodels.Entity, state string, at time.Time, description string) healthmodels.Alert {
	var ms int64
	if !at.IsZero() {
		ms = at.UnixMilli()
	}
	title := e.Properties.DisplayName
	if title == "" {
		title = e.Name
	}
	severity := ""
	if c := healthmodels.AlertFor(e, state); c != nil {
		severity = c.Severity
	}
	return healthmodels.Alert{
		ID:              fmt.Sprintf("%s/alerts/%s/%s/%d", idPrefix, e.Name, state, ms),
		SourceCreatedID: fmt.Sprintf("%s-%s_%s_%s_%d", m.Name, kind, e.Name, state, ms),
		Fired:           at, EntityName: e.Name, Entity: title, Severity: severity, Condition: "Fired",
		Name: title + " is " + strings.ToLower(state), Description: description,
		ModelID: m.ID, NoSourceLinks: true, NoModelLink: kind == healthmodels.ModelKindCustom, Source: healthmodels.AlertFromGrafana,
	}
}

// SignalIssues names the entity's signals that are Degraded or Unhealthy, for an alert's description. No values: the
// description is a label of the Grafana alert, so one that changed with every reading would resolve the alert and fire
// it again each time (the entity's page has the values).
func SignalIssues(e healthmodels.Entity) string {
	var parts []string
	for _, sg := range e.Properties.SignalGroups.AllSignals() {
		if sg.Status.HealthState != "Degraded" && sg.Status.HealthState != "Unhealthy" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(sg.Name), "nestedhealthmodel-") {
			continue // what a nesting entity stands for is named by Cause, not by this signal
		}
		name := sg.DisplayName
		if name == "" {
			name = sg.Name
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, ", ")
}
