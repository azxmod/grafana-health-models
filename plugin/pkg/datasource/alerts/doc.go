// Package alerts is the datasource's view of alerts: a model's alerts, the commitments table, firedAlerts (the
// alerts the plugin's alert rule posts), modelObjectives (per model, commitments met, missed, not measured), openCards (a team's open cards from the app, for its enriched alerts' rule)
// and the acknowledge resource.
//
// Start here: views.go (Views: New, Handlers; the grace period and the episodes it keeps), alerts.go (commitments,
// alerts, firedAlerts, postedAlerts), statealerts.go (the alerts of Azure models set to Grafana alerts, from their
// states, and their episodes), frames_alerts.go (the firedAlerts, alerts and commitments frames), opencards.go,
// acknowledge.go (the resource behind the app's Acknowledge page: Editors and Admins, and the members of a team that
// owns the alert's model, which the app decides, appdata.MayAcknowledge).
//
// Must not import: the other views (graph, history, status) or the datasource package, the app's layers (pkg/app, platform, notify, channels, features), any source.
//
// Invariants: alerts with ModelIDs is one table for many models (alerts_many.go: a modelId column, one notice for the models
// that fail, one for a list answered with an older read, healthmodels.WithStaleNotes); the history (alerts without ActiveOnly) is a row per incident (history.go, package incidents), and alertCount's Raised counts those rows; alerts with ActiveOnly reads back as far as healthmodels.LookBack and keeps the alerts firing now, so
// a short range doesn't hide one; alertCount is always one row (Active, Raised), 0 for a source without alerts;
// firedAlerts answers a source that is not ready yet (healthmodels.ErrNotReady) with no frames at all
// for a grace period (core.NotReadyTracker; the other sources' alerts wait, so none looks resolved), an error after
// it; "nothing fired" is one series at 0. An Azure Monitor model set to Grafana alerts (the app's alertsSource and
// alertsSources) has its Azure alerts left out and its states alert instead, never both. An episode (an entity's
// stretch in one state) keeps its start and description, so its alert's labels don't change; it is read from the
// history once per change of state. firedAlerts logs firedAlertsHeartbeat, which the Container Apps example's
// heartbeat alert searches for. No label is longer than healthmodels.MaxLabelRunes. acknowledge is a write (Azure's
// Alerts_ChangeState): Grafana Editors and Admins, alerts of visible models, approved tenants only.
package alerts
