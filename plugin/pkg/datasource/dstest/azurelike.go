package dstest

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// AzureLike is an Azure Monitor health model: Azure's alert on the model, and entities with states (checkout is
// Unhealthy because its error rate signal is, search is Healthy). The shop and checkout define alerts; quiet is
// Unhealthy and defines none.
type AzureLike struct {
	Source
	Changed time.Time
	// State is checkout's state, "Unhealthy" when empty; it may change between reads
	State *string
	// LastChange is the new state of the last transition the history has: checkout's state when empty (a lagging
	// history has an older one)
	LastChange string
	Reads      *atomic.Int32
	HistoryErr error
}

var _ healthmodels.AlertSource = AzureLike{}

func (AzureLike) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (a AzureLike) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return []healthmodels.Alert{{ID: "/azure/alert/1", Condition: "Fired", EntityName: "checkout", Entity: "Checkout",
		Severity: "Sev1", SourceCreatedID: "shop-key_checkout_Unhealthy_1", State: "New", ModelID: a.Prefix + a.Model}}, nil
}
func (a AzureLike) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	var entities []healthmodels.Entity
	err := json.Unmarshal([]byte(strings.Replace(`[
		{"name": "shop", "properties": {"healthState": "Unhealthy", "alerts": {"unhealthy": {"severity": "Sev1"}}}},
		{"name": "quiet", "properties": {"healthState": "Unhealthy"}},
		{"name": "search", "properties": {"healthState": "Healthy", "healthObjective": 99}},
		{"name": "checkout", "properties": {"displayName": "Checkout", "healthState": "CHECKOUT", "healthObjective": 99,
			"alerts": {"degraded": {"severity": "Sev3"}, "unhealthy": {"severity": "Sev1"}},
			"signalGroups": {"azureResource": {"signals": [
				{"name": "errors", "displayName": "Error rate", "status": {"healthState": "Unhealthy", "value": 12.5}},
				{"name": "latency", "displayName": "Latency", "status": {"healthState": "Healthy", "value": 3}}]}}}}]`, "CHECKOUT", a.CheckoutState(), 1)), &entities)
	return entities, err
}

func (a AzureLike) CheckoutState() string {
	if a.State != nil {
		return *a.State
	}
	return "Unhealthy"
}
func (a AzureLike) EntityHistory(_ context.Context, _, entity string, _, _ time.Time) (string, []healthmodels.Transition, string, error) {
	if a.Reads != nil {
		a.Reads.Add(1)
	}
	if a.HistoryErr != nil {
		return "", nil, "", a.HistoryErr
	}
	state := "Unhealthy"
	if entity == "checkout" {
		state = cmp.Or(a.LastChange, a.CheckoutState())
	}
	return "Healthy", []healthmodels.Transition{{NewState: state, PreviousState: "Healthy", OccurredAt: a.Changed}}, state, nil
}

// AzureShop is the settings with the shop on Azure's alerts: owned, notifications on.
func AzureShop() appdata.AppSettings {
	on := true
	return appdata.AppSettings{Models: map[string]appdata.ModelSettings{"/shop": {Owner: "1", Notifications: &on}}}
}

// GrafanaShop is the settings with the shop and the demo model on Grafana alerts: owned, notifications on.
func GrafanaShop() appdata.AppSettings {
	on := true
	return appdata.AppSettings{Models: map[string]appdata.ModelSettings{
		"/shop":       {AlertsSource: "grafana", Owner: "1", Notifications: &on},
		"custom/demo": {AlertsSource: "grafana", Owner: "1", Notifications: &on}}}
}
