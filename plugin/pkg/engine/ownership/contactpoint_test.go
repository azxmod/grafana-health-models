package ownership

import "testing"

// A team with only a contact point can receive, and a subscription's channel replaces the Teams channel only.
func TestAContactPointCanReceive(t *testing.T) {
	d := Destinations{"1": {TargetEnriched: "Mail"}, "2": {TargetTeams: "19:b", TargetEnriched: "Hook"}}
	if !d.CanReceive("1") || d.CanReceive("3") {
		t.Fatal("a team with a contact point only must receive, one with nothing not")
	}
	m := Model{Owner: "1", Subscriptions: map[string]Subscription{
		"2": {Kind: KindAssigned, Entities: []string{"web"}, Channel: "19:other"},
		"1": {Kind: KindFollowing, All: true}}}
	got := Route(m, d, "web")
	if len(got) != 2 || got[0].Team != "1" || !got[0].Owner || got[1].Team != "2" || got[1].Targets[TargetTeams] != "19:other" || got[1].Targets[TargetEnriched] != "Hook" {
		t.Errorf("route: %+v", got)
	}
	if c := Copies(m, d, "web"); len(c) != 1 || c[0].Team != "1" || c[0].Targets[TargetEnriched] != "Mail" {
		t.Errorf("copies: %+v", c)
	}
	// The owner with a contact point only gets the cards too
	if got := Route(m, d, "db"); len(got) != 1 || got[0].Team != "1" || !got[0].Owner {
		t.Errorf("owner route: %+v", got)
	}
}
