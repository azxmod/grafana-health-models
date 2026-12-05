package healthmodels

import "strings"

// ModelName is the model's name: the last segment of its ID, in every source. Its root entity has the same name.
func ModelName(modelID string) string {
	return modelID[strings.LastIndex(modelID, "/")+1:]
}

// IsCommitment reports whether the entity is a commitment of the model named model: it has a health objective and
// isn't the model's root entity (named like the model), whose objective is the model's own.
func IsCommitment(e Entity, model string) bool {
	return e.Properties.HealthObjective != nil && e.Name != model
}

// HasAlerts reports whether the entity defines an alert for Degraded or Unhealthy: Azure's alert configuration, or a
// custom entity's alerts. Only such entities alert, whoever raises the alert (Azure Monitor, or Grafana from the
// entity's state).
func HasAlerts(e Entity) bool {
	a := e.Properties.Alerts
	return a != nil && (a.Degraded != nil || a.Unhealthy != nil)
}

// AlertFor is the alert the entity raises while it is in state (Degraded or Unhealthy): nil when it defines none for
// that state, so it doesn't alert. Its Severity is the alert's.
func AlertFor(e Entity, state string) *AlertConfig {
	a := e.Properties.Alerts
	if a == nil {
		return nil
	}
	switch state {
	case "Degraded":
		return a.Degraded
	case "Unhealthy":
		return a.Unhealthy
	}
	return nil
}
