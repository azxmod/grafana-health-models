package operations

import (
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The models' settings and ownership (docs/contributing/design/model-ownership.md), in the operations by model ID in lower case:
// the alerts source (Azure Monitor health models) and the ownership: the owner, the
// subscriptions and Notifications (pkg/engine/ownership). A model without an entry has the defaults: Azure alerts,
// no owner, notifications on. The model page changes them through PUT model?id= (settings and
// subscriptions) and POST model/owner?id= (take, release, set), by the rules of pkg/platform/access.

// Model is one model's settings (src/models.ts): a nil or "" field is its default. The ownership's fields
// (owner, subscriptions, notifications) sit in the same JSON object.
type Model struct {
	// AlertsSource is who raises an Azure Monitor health model's alerts: "grafana", else Azure's
	AlertsSource string `json:"alertsSource,omitempty"`
	// MissingSince: when the model was first missing from a complete model list (models_prune.go); the entry is
	// removed 30 days later, cleared when the model is back
	MissingSince *time.Time `json:"missingSince,omitempty"`
	// Managed are the settings the settings file declares (the Field* names, team.go) and ManagedRows the teams whose
	// subscription it declares: the pages and the API can't change them, the file sets them at each apply
	Managed     []string `json:"managed,omitempty"`
	ManagedRows []string `json:"managedRows,omitempty"`
	// API are the settings the settings API declares (declared.go) and APIRows the subscriptions it declares, by team
	API     *Declared         `json:"api,omitempty"`
	APIRows map[string]APIRow `json:"apiRows,omitempty"`
	// APIRef is the model as the API's PUT named it
	APIRef *ModelRef `json:"apiRef,omitempty"`
	ownership.Model
}

// Clean is the settings as saved: an alerts source other than grafana is Azure's ("").
func (s Model) Clean() Model {
	if strings.EqualFold(strings.TrimSpace(s.AlertsSource), "grafana") {
		s.AlertsSource = "grafana"
	} else {
		s.AlertsSource = ""
	}
	return s
}

// ModelOf is the model's settings and ownership (the defaults for a model without an entry).
func (o Ops) ModelOf(id string) Model { return o.Models[ids.ModelKey(id)] }

// OffModel is whether the model's cards are not posted: its notifications are switched off
// (notify.Operations.ModelOff).
func (o Ops) OffModel(id string) bool { return !o.ModelOf(id).Posting() }

// RowOf is the team's subscription in the model, nil when it has none.
func RowOf(m Model, team string) *ownership.Subscription {
	if s, ok := m.Subscriptions[team]; ok {
		return &s
	}
	return nil
}
