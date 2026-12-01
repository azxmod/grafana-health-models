package teamsettings

import (
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// A result of a channel or a Workflow link the team no longer has is not shown.
func TestCurrentDeliveriesFollowTheTeamsTargets(t *testing.T) {
	all := map[string]records.Delivery{
		card.KindTeams:    {OK: false, Error: "channel"},
		card.KindWorkflow: {OK: true},
	}
	if got := currentDeliveries(all, nil); len(got) != 0 {
		t.Errorf("no settings: %v", got)
	}
	got := currentDeliveries(all, &operations.TeamShown{Channel: "19:x@thread.tacv2"})
	if len(got) != 1 || got[card.KindTeams].Error != "channel" {
		t.Errorf("a channel only: %v", got)
	}
	if got := currentDeliveries(all, &operations.TeamShown{WorkflowSet: true}); len(got) != 1 || !got[card.KindWorkflow].OK {
		t.Errorf("a Workflow link only: %v", got)
	}
}

// A team's admins are named to its members and to Grafana Admins; everyone else gets the count.
func TestTeamAdminsAreNamedToMembersAndAdminsOnly(t *testing.T) {
	names, n := adminsShown([]string{"bob", "alice"}, false, false)
	if len(names) != 0 || n != 2 {
		t.Errorf("a stranger: %v %d", names, n)
	}
	if names, n = adminsShown([]string{"bob", "alice"}, true, false); strings.Join(names, ",") != "alice,bob" || n != 2 {
		t.Errorf("a member: %v %d", names, n)
	}
	if names, _ = adminsShown([]string{"bob"}, false, true); len(names) != 1 {
		t.Errorf("an Admin: %v", names)
	}
}

// A model the prune pass stamped missing is marked for the team that owns it or has a subscription to it, no other.
func TestMissingModelsAreThoseOfTheTeamThatNoSourceLists(t *testing.T) {
	since := time.Now()
	ops := operations.Ops{Models: map[string]operations.Model{
		"/m/gone-owned": {Owner: "7", MissingSince: &since},
		"/m/gone-sub":   {Owner: "8", MissingSince: &since, Subscriptions: map[string]ownership.Subscription{"7": {Kind: "following", All: true}}},
		"/m/gone-other": {Owner: "8", MissingSince: &since},
		"/m/there":      {Owner: "7"},
	}}
	if got := missingOf(ops, "7"); strings.Join(got, ",") != "/m/gone-owned,/m/gone-sub" {
		t.Errorf("missing: %v", got)
	}
}
