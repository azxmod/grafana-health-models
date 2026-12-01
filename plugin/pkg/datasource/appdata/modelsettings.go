package appdata

import (
	"encoding/json"
	"strings"
)

// AppSettings is what the backend uses of the app plugin's operations (GET /operations) and, for
// AzureMonitorDatasource, its settings (jsonData), where the datasource's own setting of that name wins; src/settings.ts
// has them all.
type AppSettings struct {
	// Models are the models' settings by model ID in lower case (the app's model page)
	Models map[string]ModelSettings `json:"models"`
	// AzureMonitorDatasource is the UID of Grafana's Azure Monitor datasource the signals link to, as saved in the app
	// plugin's settings before it moved to the datasource's; none: no links.
	AzureMonitorDatasource string `json:"azureMonitorDatasource"`
	// Catalogs are the organization's changes to the resource type catalogs by name (TypeSet)
	Catalogs map[string]CatalogChanges `json:"catalogs"`
	// NestingDepthSetting is the app plugin's nestingDepth setting as saved (a number or text); NestingDepth is it read, 0 when
	// not set (healthmodels.ParseNestingDepth)
	NestingDepthSetting json.RawMessage `json:"nestingDepth"`
	NestingDepth        int             `json:"-"`
}

// ModelSettings are one model's settings; nil or "": the default (Azure alerts, notifications on).
type ModelSettings struct {
	// AlertsSource is who raises an Azure Monitor health model's alerts: "grafana" (the plugin, from the health
	// states), else Azure's alert rules
	AlertsSource  string `json:"alertsSource"`
	Notifications *bool  `json:"notifications"`
	// Owner is the Grafana team that owns the model
	Owner string `json:"owner"`
}

// model is the model's settings.
func (s AppSettings) model(id string) ModelSettings { return s.Models[strings.ToLower(id)] }

// AlertsSourceOf is the alerts source of an Azure Monitor health model: only "grafana" is Grafana alerts; anything
// else is Azure's.
func (s AppSettings) AlertsSourceOf(modelID string) string {
	return normalizeAlertsSource(s.model(modelID).AlertsSource)
}

// NotificationsOnFor is whether the model's alerts are posted as cards: its notifications are on (default on, owner or
// not); off, none of its alerts fires.
func (s AppSettings) NotificationsOnFor(modelID string) bool {
	n := s.model(modelID).Notifications
	return n == nil || *n
}
