package teamsettings

import (
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// The members are read once a minute, the answer and the error alike.
func TestMemberAddressesAreCachedForAMinute(t *testing.T) {
	var c memberCache
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	reads, fail := 0, false
	fetch := func() ([]string, error) {
		reads++
		if fail {
			return nil, errors.New("grafana down")
		}
		return []string{"ana@x.com"}, nil
	}
	if got, err := c.read("1", now, fetch); err != nil || len(got) != 1 || reads != 1 {
		t.Fatalf("first read: %v %v, %d reads", got, err, reads)
	}
	c.read("1", now.Add(59*time.Second), fetch)
	if reads != 1 {
		t.Errorf("read again within the minute: %d reads", reads)
	}
	c.read("2", now, fetch) // another team
	if reads != 2 {
		t.Errorf("another team shares the cache: %d reads", reads)
	}
	fail = true
	if _, err := c.read("1", now.Add(time.Minute), fetch); err == nil || reads != 3 {
		t.Fatalf("after the minute: %v, %d reads", err, reads)
	}
	// The failure is cached too: Grafana isn't asked again for every email
	fail = false
	if _, err := c.read("1", now.Add(time.Minute+10*time.Second), fetch); err == nil || reads != 3 {
		t.Errorf("the cached error: %v, %d reads", err, reads)
	}
	if got, err := c.read("1", now.Add(2*time.Minute+time.Second), fetch); err != nil || len(got) != 1 || reads != 4 {
		t.Errorf("recovered: %v %v, %d reads", got, err, reads)
	}
}

func TestMembersWithoutAUsableAddressAreNotReachable(t *testing.T) {
	if reachable([]grafana.TeamMember{{Login: "carl", Email: "carl"}, {Login: "x"}}) {
		t.Error("reachable without an address")
	}
	if !reachable([]grafana.TeamMember{{Login: "carl", Email: "carl"}, {Login: "ana", Email: " ana@x.com "}}) {
		t.Error("not reachable with one")
	}
}

// With the switch off, or without a Grafana to ask, there are no member addresses and nothing is read.
func TestTheSwitchIsOnUnlessTheTeamTurnedItOff(t *testing.T) {
	off := false
	ops := operations.Ops{Teams: map[string]operations.Team{"1": {EmailMembers: &off}}}
	if t1 := ops.Teams["1"]; t1.MembersEmailed() || !(operations.Team{}).MembersEmailed() {
		t.Error("the switch is on unless a team turned it off")
	}
}

func TestTestModelOrder(t *testing.T) {
	listed := []notify.TestModel{{ID: "custom/a", Name: "A"}, {ID: "custom/b", Name: "B"}, {ID: "custom/c", Name: "C"}, {ID: "custom/d", Name: "D"}}
	model := func(owner string, subs map[string]ownership.Subscription) operations.Model {
		return operations.Model{Model: ownership.Model{Owner: owner, Subscriptions: subs}}
	}
	ops := operations.Ops{Models: map[string]operations.Model{
		"custom/a": model("9", map[string]ownership.Subscription{"1": {Kind: ownership.KindFollowing, All: true}}),
		"custom/b": model("9", map[string]ownership.Subscription{"1": {Kind: ownership.KindAssigned, Entities: []string{"x"}}}),
		"custom/c": model("1", nil),
	}, Teams: map[string]operations.Team{}}
	pick := func() string { return pickTestModel(ops, "1", listed).ID }
	if got := pick(); got != "custom/c" {
		t.Errorf("an owned model comes before one acted on and one followed: %s", got)
	}
	delete(ops.Models, "custom/c")
	if got := pick(); got != "custom/b" {
		t.Errorf("acting comes before following: %s", got)
	}
	delete(ops.Models, "custom/b")
	if got := pick(); got != "custom/a" {
		t.Errorf("following: %s", got)
	}
	ops.Teams["1"] = operations.Team{DefaultModels: []string{"CUSTOM/D"}}
	if got := pickTestModel(ops, "1", listed); got.ID != "custom/d" || got.Name != "D" {
		t.Errorf("the default model, whatever its case: %+v", got)
	}
	// A default model that is no longer listed is passed over
	ops.Teams["1"] = operations.Team{DefaultModels: []string{"custom/gone"}}
	if got := pick(); got != "custom/a" {
		t.Errorf("a default model that isn't listed: %s", got)
	}
	delete(ops.Models, "custom/a")
	if got := pick(); got != "" {
		t.Errorf("a team with no model: %s", got)
	}
}
