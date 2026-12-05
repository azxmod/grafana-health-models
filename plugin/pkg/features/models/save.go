package models

import (
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/changes"
)

// modelSave is PUT model?id=: each part optional (nil: unchanged), so the page's boxes save on their own, and each
// names only what it changes: settings by field, a subscription by its team.
type modelSave struct {
	// Rev is the revision of the model's document the page read (operations.Stale); none: no check
	Rev           *int64  `json:"rev"`
	AlertsSource  *string `json:"alertsSource"`
	Notifications *bool   `json:"notifications"`
	// Expect are the settings above as the page read them: a save of a field that is not what the page read is stale
	Expect *modelExpect `json:"expect"`
	// Subscription sets (Value) or ends (Value null) one team's subscription
	Subscription *subscriptionEdit `json:"subscription"`
}

// change is the save as a change to apply (changes.ApplyModel).
func (in modelSave) change() changes.ModelChange {
	c := changes.ModelChange{AlertsSource: in.AlertsSource, Notifications: in.Notifications}
	if e := in.Subscription; e != nil {
		c.Subscriptions = []changes.SubscriptionChange{{Team: e.Team, Value: e.Value}}
	}
	return c
}

// subscriptionEdit is one team's subscription row replaced; Expect is the row as the page read it (null: there was none).
type subscriptionEdit struct {
	Team   string                  `json:"team"`
	Value  *ownership.Subscription `json:"value"`
	Expect *ownership.Subscription `json:"expect"`
}
