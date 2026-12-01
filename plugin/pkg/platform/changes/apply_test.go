package changes

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

var who = audit.Auditor{By: "alice", Now: time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)}

func ptr[T any](v T) *T { return &v }

func status(t *testing.T, err error) int {
	t.Helper()
	w := &statusWriter{}
	reply.SaveFailed(w, err, func() string { return "" })
	return w.code
}

type statusWriter struct {
	code int
	h    http.Header
}

func (w *statusWriter) Header() http.Header {
	if w.h == nil {
		w.h = http.Header{}
	}
	return w.h
}
func (w *statusWriter) Write(b []byte) (int, error) { return len(b), nil }
func (w *statusWriter) WriteHeader(c int)           { w.code = c }

func TestATeamChangeSetsOnlyWhatItNamesAndStampsTheChange(t *testing.T) {
	before := operations.Team{Channel: "19:a@thread.tacv2", Slack: "C0123456789"}
	got, res, err := ApplyTeam("7", before, TeamChange{DefaultModels: &[]string{"custom/online-shop"}, Email: &[]string{" a@x.com ", "a@x.com"}}, TeamEnv{}, who)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.DefaultModels, ",") != "custom/online-shop" || strings.Join(got.Email, ",") != "a@x.com" || got.Channel != before.Channel || got.Slack != before.Slack {
		t.Errorf("settings: %+v", got)
	}
	if res.What != "email addresses, default models" || got.LastChange == nil || got.LastChange.By != "alice" || !got.LastChange.At.Equal(who.Now) {
		t.Errorf("what %q, lastChange %+v", res.What, got.LastChange)
	}
	if !res.DropEmail || res.DropChannel || res.DropSlack || res.DropWorkflow {
		t.Errorf("the destinations that changed: %+v", res)
	}
}

func TestATeamChangeThatChangesNothingStampsNothing(t *testing.T) {
	prev := &ownership.Change{By: "bob", At: who.Now.Add(-time.Hour), What: "channel"}
	before := operations.Team{Channel: "19:a@thread.tacv2", LastChange: prev}
	got, res, err := ApplyTeam("7", before, TeamChange{Channel: ptr("19:a@thread.tacv2")}, TeamEnv{}, who)
	if err != nil || res.What != "" || got.LastChange != prev || res.DropChannel {
		t.Errorf("the same channel again: %+v %+v %v", got, res, err)
	}
}

func TestATeamChangeIsRefusedForWhatCantBeSaved(t *testing.T) {
	for name, c := range map[string]TeamChange{
		"channel":      {Channel: ptr("general")},
		"link":         {Workflow: ptr("http://x")},
		"contactpoint": {ContactPoint: ptr("Pager")},
	} {
		_, _, err := ApplyTeam("7", operations.Team{}, c, TeamEnv{CheckContactPoints: true, ContactPoints: []string{"Mail"}, Key: seal.Key("k")}, who)
		if got := status(t, err); got != http.StatusBadRequest {
			t.Errorf("%s: %d (%v)", name, got, err)
		}
	}
	if _, _, err := ApplyTeam("7", operations.Team{}, TeamChange{ContactPoint: ptr("Mail")}, TeamEnv{CheckContactPoints: true, ContactPoints: []string{"Mail"}}, who); err != nil {
		t.Errorf("a contact point Grafana has: %v", err)
	}
}

func TestAWorkflowLinkIsSealedAndNeedsTheKey(t *testing.T) {
	link := "https://prod-12.westus.logic.azure.com:443/workflows/abc/triggers/manual/paths/invoke?api-version=2016-06-01&sig=x"
	if _, _, err := ApplyTeam("7", operations.Team{}, TeamChange{Workflow: &link}, TeamEnv{}, who); err == nil || !strings.Contains(err.Error(), "encryption key") {
		t.Errorf("without a key: %v", err)
	}
	if _, _, err := ApplyTeam("7", operations.Team{}, TeamChange{Workflow: &link}, TeamEnv{Key: seal.Key("k"), StateKeyErr: errors.New("short")}, who); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Errorf("an invalid key: %v", err)
	}
	key := mustKey(t)
	got, res, err := ApplyTeam("7", operations.Team{}, TeamChange{Workflow: &link}, TeamEnv{Key: key}, who)
	if err != nil || !seal.IsSealed(got.Workflow) || !res.DropWorkflow || res.What != "workflow link set" {
		t.Fatalf("sealed: %+v %+v %v", got, res, err)
	}
	// The same link again is no change (a sealed link is never the same bytes)
	again, res, err := ApplyTeam("7", got, TeamChange{Workflow: &link}, TeamEnv{Key: key}, who)
	if err != nil || again.Workflow != got.Workflow || res.What != "" || res.DropWorkflow {
		t.Errorf("the same link: %+v %v", res, err)
	}
	none := ""
	cleared, res, _ := ApplyTeam("7", got, TeamChange{Workflow: &none}, TeamEnv{Key: key}, who)
	if cleared.Workflow != "" || res.What != "workflow link removed" || !res.DropWorkflow {
		t.Errorf("removed: %+v %+v", cleared, res)
	}
}

func mustKey(t *testing.T) seal.Key {
	t.Helper()
	k, err := seal.ParseKey("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	if err != nil {
		t.Fatalf("no key: %v", err)
	}
	return k
}

var modelEnv = ModelEnv{CanReceive: func(string) bool { return true }, ValidChannel: func(c string) (string, error) { return c, nil }}

func TestAModelChangeSetsSettingsAndSubscriptions(t *testing.T) {
	sub := ownership.Subscription{Kind: ownership.KindAssigned, Entities: []string{"b", "a"}}
	got, what, err := ApplyModel(operations.Model{}, ModelChange{AlertsSource: ptr("Grafana"), Notifications: ptr(true),
		Subscriptions: []SubscriptionChange{{Team: "7", Value: &sub}}}, modelEnv, who)
	if err != nil || got.AlertsSource != "grafana" || !got.Posting() || strings.Join(got.Subscriptions["7"].Entities, ",") != "a,b" {
		t.Fatalf("%+v %v", got, err)
	}
	if what != "notifications on, alerts source grafana, subscriptions" || got.LastChange == nil || got.LastChange.What != what {
		t.Errorf("what %q lastChange %+v", what, got.LastChange)
	}
	again, what, err := ApplyModel(got, ModelChange{AlertsSource: ptr("grafana")}, modelEnv, audit.Auditor{By: "alice", Now: who.Now.Add(time.Hour)})
	if err != nil || what != "" || again.LastChange != got.LastChange {
		t.Errorf("nothing changed: %q %v", what, err)
	}
	ended, what, _ := ApplyModel(got, ModelChange{Subscriptions: []SubscriptionChange{{Team: "7"}}}, modelEnv, who)
	if len(ended.Subscriptions) != 0 || what != "subscriptions" {
		t.Errorf("ended: %+v %q", ended.Subscriptions, what)
	}
}

func TestAModelChangeIsRefusedWhenATeamCantReceive(t *testing.T) {
	env := ModelEnv{CanReceive: func(string) bool { return false }, ValidChannel: modelEnv.ValidChannel}
	sub := ownership.Subscription{Kind: ownership.KindAssigned, Entities: []string{"a"}}
	_, _, err := ApplyModel(operations.Model{}, ModelChange{Subscriptions: []SubscriptionChange{{Team: "7", Value: &sub}}}, env, who)
	if status(t, err) != http.StatusBadRequest {
		t.Errorf("a team with no channel: %v", err)
	}
	bad := func(string) (string, error) { return "", errors.New("needs the bot") }
	_, _, err = ApplyModel(operations.Model{}, ModelChange{Subscriptions: []SubscriptionChange{{Team: "7", Value: &sub}}}, ModelEnv{CanReceive: env.CanReceive, ValidChannel: bad}, who)
	if err == nil || !strings.Contains(err.Error(), "needs the bot") {
		t.Errorf("a channel the bot can't post to: %v", err)
	}
}

func TestAFollowChangesOnlyAFollowingSubscription(t *testing.T) {
	all := ownership.Subscription{All: true, Filter: "unhealthy"}
	got, what, err := ApplyFollow("7", operations.Model{}, FollowChange{TeamName: "Customers", Subscription: &all}, modelEnv, who)
	if err != nil || what != "Customers follows" || got.Subscriptions["7"].Kind != ownership.KindFollowing {
		t.Fatalf("%+v %q %v", got.Subscriptions, what, err)
	}
	ended, what, _ := ApplyFollow("7", got, FollowChange{TeamName: "Customers"}, modelEnv, who)
	if what != "Customers stopped following" || len(ended.Subscriptions) != 0 {
		t.Errorf("ended: %q %+v", what, ended.Subscriptions)
	}
	assigned := operations.Model{Model: ownership.Model{Subscriptions: ownership.Assigned(map[string][]string{"7": {"a"}})}}
	if _, _, err := ApplyFollow("7", assigned, FollowChange{Subscription: &all}, modelEnv, who); status(t, err) != http.StatusForbidden {
		t.Errorf("the owner's row: %v", err)
	}
	if _, _, err := ApplyFollow("7", operations.Model{}, FollowChange{Subscription: &ownership.Subscription{}}, modelEnv, who); status(t, err) != http.StatusBadRequest {
		t.Errorf("nothing to follow: %v", err)
	}
}

func TestOwnerActions(t *testing.T) {
	taken, what, err := ApplyOwner(operations.Model{}, OwnerChange{Action: OwnerTake, Team: "7", TeamName: "Application"}, who)
	if err != nil || taken.Owner != "7" || what != "taken for Application" || taken.OwnerChange == nil || taken.OwnerChange.By != "alice" {
		t.Fatalf("take: %+v %q %v", taken, what, err)
	}
	if again, what, err := ApplyOwner(taken, OwnerChange{Action: OwnerTake, Team: "7"}, who); err != nil || what != "" || again.OwnerChange != taken.OwnerChange {
		t.Errorf("take again: %q %v", what, err)
	}
	if _, _, err := ApplyOwner(taken, OwnerChange{Action: OwnerTake, Team: "8"}, who); !errors.Is(err, ownership.ErrOwned) {
		t.Errorf("take an owned model: %v", err)
	}
	set, what, _ := ApplyOwner(taken, OwnerChange{Action: OwnerSet, Team: "8", TeamName: "Platform"}, who)
	if set.Owner != "8" || what != "owner set to Platform" {
		t.Errorf("set: %+v %q", set.Owner, what)
	}
	reset, what, _ := ApplyOwner(set, OwnerChange{Action: OwnerSet}, who)
	if reset.Owner != "" || what != "owner reset" {
		t.Errorf("reset: %q %q", reset.Owner, what)
	}
	released, what, _ := ApplyOwner(taken, OwnerChange{Action: OwnerRelease}, who)
	if released.Owner != "" || what != "owner removed" {
		t.Errorf("release: %q %q", released.Owner, what)
	}
	if _, _, err := ApplyOwner(taken, OwnerChange{Action: "steal"}, who); status(t, err) != http.StatusBadRequest {
		t.Errorf("an unknown action: %v", err)
	}
}

func TestReorderingTheDefaultModelsIsAChangeAndTheSameListIsNot(t *testing.T) {
	before := operations.Team{DefaultModels: []string{"custom/a", "custom/b"}}
	got, res, err := ApplyTeam("7", before, TeamChange{DefaultModels: &[]string{"custom/b", "custom/a"}}, TeamEnv{}, who)
	if err != nil || strings.Join(got.DefaultModels, ",") != "custom/b,custom/a" || res.What != "default models" {
		t.Errorf("reordered: %+v %q %v", got.DefaultModels, res.What, err)
	}
	if _, res, err := ApplyTeam("7", before, TeamChange{DefaultModels: &[]string{"custom/a", "custom/b"}}, TeamEnv{}, who); err != nil || res.What != "" {
		t.Errorf("the same list: %q %v", res.What, err)
	}
	// An empty list clears them
	if got, _, err := ApplyTeam("7", before, TeamChange{DefaultModels: &[]string{}}, TeamEnv{}, who); err != nil || len(got.DefaultModels) != 0 {
		t.Errorf("cleared: %+v %v", got.DefaultModels, err)
	}
}
