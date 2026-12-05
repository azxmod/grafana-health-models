package changes

import (
	"net/http"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func TestAPageCantChangeWhatTheSettingsFileManages(t *testing.T) {
	team := operations.Team{Slack: "C0123456789", Managed: []string{operations.FieldSlack}}
	if _, _, err := ApplyTeam("7", team, TeamChange{Slack: ptr("C9999999999")}, TeamEnv{}, who); status(t, err) != http.StatusLocked {
		t.Errorf("a managed setting: %v", err)
	}
	if _, _, err := ApplyTeam("7", team, TeamChange{Slack: ptr("C0123456789")}, TeamEnv{}, who); err != nil {
		t.Errorf("the same value again: %v", err)
	}
	if got, _, err := ApplyTeam("7", team, TeamChange{DefaultModels: &[]string{"custom/online-shop"}}, TeamEnv{}, who); err != nil || len(got.DefaultModels) == 0 {
		t.Errorf("another setting of the same team stays editable: %v", err)
	}
	managed := []string{operations.FieldSlack}
	if got, _, err := ApplyTeam("7", team, TeamChange{Slack: ptr("C9999999999"), Managed: &managed}, TeamEnv{}, who); err != nil || got.Slack != "C9999999999" {
		t.Errorf("the file itself: %v", err)
	}

	m := operations.Model{Managed: []string{operations.FieldNotifications, operations.FieldOwner}, ManagedRows: []string{"7"}}
	if _, _, err := ApplyModel(m, ModelChange{Notifications: ptr(true)}, modelEnv, who); status(t, err) != http.StatusLocked {
		t.Errorf("a managed model setting: %v", err)
	}
	if _, _, err := ApplyModel(m, ModelChange{AlertsSource: ptr("grafana")}, modelEnv, who); err != nil {
		t.Errorf("another setting of the same model: %v", err)
	}
	sub := ownership.Subscription{Kind: ownership.KindAssigned, Entities: []string{"a"}}
	if _, _, err := ApplyModel(m, ModelChange{Subscriptions: []SubscriptionChange{{Team: "7", Value: &sub}}}, modelEnv, who); status(t, err) != http.StatusLocked {
		t.Errorf("a managed subscription: %v", err)
	}
	if _, _, err := ApplyModel(m, ModelChange{Subscriptions: []SubscriptionChange{{Team: "8", Value: &sub}}}, modelEnv, who); err != nil {
		t.Errorf("another team's subscription: %v", err)
	}
	if _, _, err := ApplyFollow("7", m, FollowChange{Subscription: &ownership.Subscription{All: true}}, modelEnv, who); status(t, err) != http.StatusLocked {
		t.Errorf("a managed follow: %v", err)
	}
	if _, _, err := ApplyOwner(m, OwnerChange{Action: OwnerSet, Team: "8"}, who); status(t, err) != http.StatusLocked {
		t.Errorf("a managed owner: %v", err)
	}
	if _, _, err := ApplyOwner(m, OwnerChange{Action: OwnerSet, Team: "8", FromFile: true}, who); err != nil {
		t.Errorf("the file sets the owner: %v", err)
	}
}
