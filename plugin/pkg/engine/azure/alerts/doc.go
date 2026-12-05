// Package alerts reads and changes Azure Monitor alerts (Microsoft.AlertsManagement) as the datasource's Azure
// identity. Health model alerts use it now (pkg/engine/sources/azure maps them to healthmodels types and decides which
// may be acknowledged); standard Azure Monitor alerts can use it later.
//
// Start here: alerts.go. Fired, Since (every model's, one query) and ForTarget list alerts through Resource Graph (the alertsmanagementresources
// table, newest first; ForTarget takes the alerts of a model and of any model of its name in its subscription, because
// Azure names a moved model by its old resource group: the caller decides which are the model's), Get reads one alert (Alerts_GetById), ChangeState sets its state (Alerts_ChangeState).
// They call through pkg/engine/azure's Client (its Resource Graph helper and Do), on APIVersion, the newest GA version with
// both operations (Learn: Alerts Management REST API).
//
// Must not import: anything of ours but pkg/engine/azure; it knows nothing about health models (Alert and Details are its
// own types) or about which alerts may be changed.
//
// Invariants: an alert's path is rebuilt from its ID's validated subscription, scope segments and GUID (Path), under its
// target resource, where Azure checks the roles, and values
// placed in a Resource Graph query are refused if they could end the quoted string. The one write is ChangeState:
// POST …/changestate with newState as a query parameter and no body; nothing here calls it on its own.
package alerts
