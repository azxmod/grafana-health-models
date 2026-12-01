package operations

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// testKey and otherKey are 32 bytes in base64.
const (
	testKey  = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	otherKey = "Hx4dHBsaGRgXFhUUExIREA8ODQwLCgkIBwYFBAMCAQA="
)

const planLink = "https://prod-1.uksouth.logic.azure.com/workflows/secret-signature"

func keyOf(t *testing.T, s string) seal.Key {
	t.Helper()
	k, err := seal.ParseKey(s)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func subscribed(team string) Model {
	return Model{Model: ownership.Model{Owner: "1", Subscriptions: map[string]ownership.Subscription{
		team: {Kind: ownership.KindAssigned, Entities: []string{"web"}}}}}
}

// The channels only copies go to: a Following subscription's own channel, and the channel of a team that owns nothing.
// The notifier gets the channel's team (its group) with a team's own Teams channel, by kind; a team without one has none.
func TestTeamsForNotifierHaveTheirChannelsSpace(t *testing.T) {
	o := Ops{Teams: map[string]Team{"1": {Channel: "19:a@x", TeamsTeam: "group-1"}, "2": {Channel: "19:b@x"}}}
	got := map[string]map[string]string{}
	for _, tm := range o.TeamsForNotifier() {
		got[tm.ID] = tm.Spaces
	}
	if got["1"][card.KindTeams] != "group-1" || len(got["2"]) != 0 {
		t.Errorf("spaces: %v", got)
	}
}

func TestEmailTargetsFollowTheMembersSwitch(t *testing.T) {
	off := false
	for name, c := range map[string]struct {
		team    Team
		channel bool
		want    string
	}{
		"members only, on by default":  {Team{}, true, card.EmailMembersTarget("1")},
		"members only, no SMTP":        {Team{}, false, ""},
		"members only, switched off":   {Team{EmailMembers: &off}, true, ""},
		"listed addresses":             {Team{Email: []string{"a@x.com", "b@x.com"}, EmailMembers: &off}, false, "a@x.com, b@x.com"},
		"listed, members switched off": {Team{Email: []string{"a@x.com"}, EmailMembers: &off}, true, "a@x.com"},
		"listed and the members":       {Team{Email: []string{"a@x.com"}}, true, "a@x.com, " + card.EmailMembersTarget("1")},
	} {
		if got := c.team.Targets(nil, "1", nil, func() bool { return c.channel })[card.KindEmail]; got != c.want {
			t.Errorf("%s: target %q, want %q", name, got, c.want)
		}
	}
}

// A team that was never saved emails its members when it owns, acts on or follows a model; each team's target is its own,
// and a team whose members have no address has no email destination.
func TestEmailDestinationsOfTeamsThatWereNeverSaved(t *testing.T) {
	o := Ops{emailChannel: true, membersReach: func(team string) bool { return team != "9" },
		Models: map[string]Model{"custom/shop": {Model: ownership.Model{Owner: "1", Subscriptions: map[string]ownership.Subscription{
			"2": {Kind: ownership.KindAssigned, Entities: []string{"web"}}, "9": {Kind: ownership.KindFollowing, All: true}}}}}}
	d := o.Destinations()
	if d["1"][card.KindEmail] != card.EmailMembersTarget("1") || d["2"][card.KindEmail] != card.EmailMembersTarget("2") {
		t.Errorf("destinations %v", d)
	}
	if _, ok := d["9"]; ok || !o.MembersUnreachable("9") || o.MembersUnreachable("1") {
		t.Errorf("a team whose members have no address: %v, unreachable %v", d["9"], o.MembersUnreachable("9"))
	}
	o.emailChannel = false
	if len(o.Destinations()) != 0 {
		t.Errorf("without email sending: %v", o.Destinations())
	}
}

func TestFollowOnlyChannels(t *testing.T) {
	o := Ops{Teams: map[string]Team{"1": {Channel: "19:a@x"}, "2": {Channel: "19:b@x"}, "3": {Channel: "19:c@x"}},
		Models: map[string]Model{"custom/shop": {Model: ownership.Model{Owner: "1", Subscriptions: map[string]ownership.Subscription{
			"2": {Kind: ownership.KindFollowing, All: true},
			"3": {Kind: ownership.KindFollowing, All: true, Channel: "19:o@x"},
			"1": {Kind: ownership.KindFollowing, All: true}}}}}}
	got := strings.Join(o.followOnlyChannels(), " ")
	if !strings.Contains(got, "19:b@x") || !strings.Contains(got, "19:o@x") || strings.Contains(got, "19:a@x") || strings.Contains(got, "19:c@x") {
		t.Errorf("follow-only channels: %s", got)
	}
}

func TestMergeRows(t *testing.T) {
	ty := func(t, n string) resourcetypes.Type { return resourcetypes.Type{Type: t, Name: n} }
	base := []resourcetypes.Type{ty("a", "A"), ty("b", "B")}
	// The page removes b and adds c; someone else edited a
	merged, ok := MergeRows(base, []resourcetypes.Type{ty("a", "A"), ty("c", "C")}, []resourcetypes.Type{ty("a", "A2"), ty("b", "B")})
	if !ok || len(merged) != 2 || merged[0] != ty("a", "A2") || merged[1] != ty("c", "C") {
		t.Errorf("merged = %+v %v", merged, ok)
	}
	// Both edit b, differently
	if _, ok := MergeRows(base, []resourcetypes.Type{ty("a", "A"), ty("b", "B1")}, []resourcetypes.Type{ty("a", "A"), ty("b", "B2")}); ok {
		t.Error("merged a row both changed")
	}
	// Both make the same edit
	if m, ok := MergeRows(base, []resourcetypes.Type{ty("a", "A"), ty("b", "B2")}, []resourcetypes.Type{ty("a", "A"), ty("b", "B2")}); !ok || len(m) != 2 {
		t.Errorf("same edit: %+v %v", m, ok)
	}
	if _, ok := MergeRows(nil, nil, nil); ok {
		t.Error("merged without a base")
	}
}

func TestWarnUnreadableOncePerTeam(t *testing.T) {
	o := &Store{}
	o.warnUnreadable("1")
	o.warnUnreadable("1")
	n := 0
	o.warned.Range(func(_, _ any) bool { n++; return true })
	if n != 1 {
		t.Errorf("%d teams remembered", n)
	}
}

// A link the key doesn't open is no Workflow target: the team falls back to its channel, or can't receive; the page
// is told, and the API never carries the link.
func TestUnreadableWorkflowLinkFallsBack(t *testing.T) {
	sealed, err := keyOf(t, otherKey).Seal(planLink, LinkAAD("1"))
	if err != nil {
		t.Fatal(err)
	}
	warned := map[string]int{}
	ops := Ops{Teams: map[string]Team{
		"1": {Workflow: sealed, Channel: "19:a@thread.tacv2"},
		"2": {Workflow: sealed}},
		key: keyOf(t, testKey), unreadable: func(team string) { warned[team]++ }}
	n := ops.ForNotifier()
	if len(n.Teams) != 1 || n.Teams[0].ID != "1" || n.Teams[0].Targets[card.KindWorkflow] != "" ||
		n.Teams[0].Targets[card.KindTeams] != "19:a@thread.tacv2" {
		t.Errorf("fallback: %+v", n.Teams)
	}
	if ops.Destinations().CanReceive("2") {
		t.Error("the team with no channel receives")
	}
	if warned["1"] == 0 || warned["2"] == 0 {
		t.Errorf("not told: %v", warned)
	}
	sh := ops.Shown().Teams["2"]
	if sh.WorkflowState != LinkUnreadable || !sh.WorkflowSet {
		t.Errorf("shown: %+v", sh)
	}
}

// A link sealed for one team doesn't open for another.
func TestAWorkflowLinkMovedToAnotherTeamIsUnreadable(t *testing.T) {
	k := keyOf(t, testKey)
	sealed, _ := k.Seal(planLink, LinkAAD("1"))
	ops := Ops{Teams: map[string]Team{"1": {Workflow: sealed}, "2": {Workflow: sealed}}, key: k}
	if got := ops.Shown().Teams["1"].WorkflowState; got != "" {
		t.Errorf("its own team: %q", got)
	}
	if got := ops.Shown().Teams["2"].WorkflowState; got != LinkUnreadable {
		t.Errorf("another team: %q", got)
	}
}

// Removing a team writes the models that name it first and the team's own document last, so a stop in between
// leaves a team nobody names, never a model naming a team that has no document.
func TestRemovingATeamWritesItsDocumentLast(t *testing.T) {
	prev := Ops{
		Teams:  map[string]Team{"1": {Channel: "19:a@thread.tacv2"}, "7": {Channel: "19:g@thread.tacv2"}},
		Models: map[string]Model{"custom/shop": subscribed("7")},
		revs:   Revs{state.KindTeam: {"1": 1, "7": 3}, state.KindModel: {"custom/shop": 2}},
	}
	next := Ops{Teams: map[string]Team{"1": prev.Teams["1"]}, Models: map[string]Model{"custom/shop": subscribed("1")}}
	ops, bump := diffOps(prev, next)
	if len(ops) != 2 || ops[0].Kind != state.KindModel || ops[0].Rev != 2 || ops[1].Kind != state.KindTeam || !ops[1].Delete || ops[1].Key != "7" || ops[1].Rev != 3 {
		t.Fatalf("ops = %+v; want the model, then the team's deletion", ops)
	}
	revs := prev.revs.clone()
	bump(revs, []int64{9, 0})
	if revs[state.KindModel]["custom/shop"] != 9 || revs[state.KindTeam]["7"] != 0 {
		t.Errorf("revisions after = %v", revs)
	}
	// A new team's document comes before the model that subscribes it
	next = Ops{Teams: map[string]Team{"1": prev.Teams["1"], "7": prev.Teams["7"], "8": {Channel: "19:h@thread.tacv2"}},
		Models: map[string]Model{"custom/shop": subscribed("8")}, revs: prev.revs}
	prev.Models["custom/shop"] = subscribed("7")
	ops, _ = diffOps(prev, next)
	if len(ops) != 2 || ops[0].Kind != state.KindTeam || ops[1].Kind != state.KindModel {
		t.Errorf("ops = %+v; want the new team, then the model", ops)
	}
}
