package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The teams of these tests: app-a (ID 1) and app-b (ID 2) are subscribed (Assigned) to checkout, platform (ID 3) owns the shop
// model. Routed by pkg/engine/ownership, as the app does.
func ownedOps() Operations {
	return opsOf(ownership.Model{Owner: "3", Subscriptions: ownership.Assigned(map[string][]string{"1": {"checkout"}, "2": {"checkout", "search"}})},
		Team{ID: "1", Targets: bot("19:app-a@thread.tacv2")}, Team{ID: "2", Targets: bot("19:app-b@thread.tacv2")},
		Team{ID: "3", Targets: bot("19:chan@thread.tacv2")})
}

func bot(ch string) map[string]string { return map[string]string{card.KindTeams: ch} }

// opsOf are the operations with the shop model as the ownership says, over the teams that can receive.
func opsOf(m ownership.Model, teams ...Team) Operations {
	d := ownership.Destinations{}
	for _, t := range teams {
		d[t.ID] = t.Targets
	}
	return Operations{Notifications: true, Teams: teams,
		Route: func(model, entity string) []string {
			var ids []string
			if strings.EqualFold(model, notifytest.ShopID) {
				for _, r := range ownership.Route(m, d, entity) {
					ids = append(ids, r.Team)
				}
			}
			return ids
		},
		Owners: func() []string { return ownership.Owners(map[string]ownership.Model{"shop": m}) }}
}

func on(entity, status string) card.Payload {
	a := alert(status, "Unhealthy")
	a.Labels["entity"] = entity
	return card.Payload{Alerts: []card.Alert{a}}
}

func teamIDs(teams []Team) string {
	var out []string
	for _, t := range teams {
		out = append(out, t.ID)
	}
	return strings.Join(out, ",")
}

func TestCardsGoToTheOwnerAndTheActTeams(t *testing.T) {
	o := ownedOps()
	for entity, want := range map[string]string{"checkout": "1,2,3", "search": "2,3", "web": "3"} {
		if got := teamIDs(o.route(on(entity, "firing"))); got != want {
			t.Errorf("%s: teams %s, want %s", entity, got, want)
		}
	}
	errorCard := card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"}}}}
	if got := teamIDs(ownedOps().route(errorCard)); got != "3" {
		t.Errorf("the error card goes to %s, want the owner", got)
	}
	// The only owner can't receive: the teams that can do
	o = opsOf(ownership.Model{Owner: "9"}, Team{ID: "1", Targets: bot("19:app-a@thread.tacv2")})
	if got := teamIDs(o.route(errorCard)); got != "1" {
		t.Errorf("the error card with an owner that can't receive goes to %s, want every team that can", got)
	}
}

// An Assigned team without a channel doesn't count: the owner's card is the only one.
func TestAnActTeamWithoutAChannelGetsNoCard(t *testing.T) {
	o := opsOf(ownership.Model{Owner: "3", Subscriptions: ownership.Assigned(map[string][]string{"1": {"checkout"}, "2": {"search"}})},
		Team{ID: "2", Targets: bot("19:app-b@thread.tacv2")}, Team{ID: "3", Targets: bot("19:chan@thread.tacv2")})
	for entity, want := range map[string]string{"checkout": "3", "search": "2,3"} {
		if got := teamIDs(o.route(on(entity, "firing"))); got != want {
			t.Errorf("%s: teams %s, want %s", entity, got, want)
		}
	}
	// An owner without a channel either: nobody
	o = opsOf(ownership.Model{Owner: "3"}, Team{ID: "2", Targets: bot("19:app-b@thread.tacv2")})
	if got := o.route(on("web", "firing")); len(got) != 0 {
		t.Errorf("owner without a channel got %s", teamIDs(got))
	}
}

// Each owner gets its own card of the group and mutes only its own; a resolve reaches each.
func TestEachOwnerHasItsOwnCardAndMute(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = ownedOps
	firing := on("checkout", "firing")
	sendAll(t, n, firing)
	if got := strings.Join(f.PostedTo, "|"); got != "19:app-a@thread.tacv2|19:app-b@thread.tacv2|19:chan@thread.tacv2" {
		t.Fatalf("posted to %s, want a card in the owner's channel and each acting team's", got)
	}
	groupA, groupB := card.TeamGroup("1", card.GroupKey(firing)), card.TeamGroup("2", card.GroupKey(firing))
	if card.MuteKey(groupA) == card.MuteKey(groupB) {
		t.Error("the two cards' Mute links are the same")
	}
	// app-a mutes its card; app-b's still gets the next phase in its thread
	if err := n.messages.SetMute(groupA, records.Mute{At: time.Now().UTC(), Until: time.Now().Add(time.Hour).UTC()}); err != nil {
		t.Fatal(err)
	}
	degraded := on("checkout", "firing")
	degraded.Alerts[0].Labels["state"] = "Degraded"
	sendAll(t, n, degraded)
	if len(f.Replies) != 2 {
		t.Errorf("replies %d, want two: the owner's and app-b's thread, not app-a's", len(f.Replies))
	}
	// A resolve closes both cards, also one the ownership no longer names
	n.ops = func() Operations {
		return opsOf(ownership.Model{Owner: "1"}, Team{ID: "1", Targets: bot("19:app-a@thread.tacv2")})
	}
	sendAll(t, n, on("checkout", "resolved"))
	if open := n.messages.Open(); len(open) != 0 {
		t.Errorf("open cards after the resolve: %v", open)
	}
	if f.Posts != 3 {
		t.Errorf("posts %d, want the three cards only", f.Posts)
	}
}

func TestANotificationNoOwnerGetsPostsNothing(t *testing.T) {
	f := &fakeBot{}
	n, _ := testNotifier(t, f)
	n.ops = func() Operations { return opsOf(ownership.Model{}, ownedOps().Teams...) }
	sendAll(t, n, on("web", "firing"))
	if f.Posts != 0 {
		t.Errorf("posts %d, want none", f.Posts)
	}
}

// Two cards for one channel are one: the owner and an acting team on the same channel get the acting team's card; an
// owner that follows its own model gets no copy.
func TestOneCardPerChannel(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	m := ownership.Model{Owner: "3", Subscriptions: map[string]ownership.Subscription{
		"1": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"3": {Kind: ownership.KindFollowing, All: true},
	}}
	teams := []Team{{ID: "1", Targets: bot("19:chan@thread.tacv2")}, {ID: "3", Targets: bot("19:chan@thread.tacv2")}}
	n.ops = func() Operations {
		o := opsOf(m, teams...)
		d := ownership.Destinations{"1": teams[0].Targets, "3": teams[1].Targets}
		o.Copies = func(string, string) []ownership.Copy { return ownership.Copies(m, d, "checkout") }
		o.OwnerTeam = func(string) string { return "3" }
		o.OwnerCard = func(model, entity string) string {
			for _, r := range ownership.Route(m, d, entity) {
				if r.Owner {
					return r.Team
				}
			}
			return ""
		}
		return o
	}
	sendAll(t, n, on("checkout", "firing"))
	got := f.posted["19:chan@thread.tacv2"]
	if len(got) != 1 || got[0].Team != "1" || got[0].Follow != nil {
		t.Fatalf("posts in the shared channel: %+v, want the acting team's one card", got)
	}
}
