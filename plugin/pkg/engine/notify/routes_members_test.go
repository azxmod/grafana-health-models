package notify

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// nobody is a channel with nobody to send to.
type nobody struct{ seen }

func (*nobody) Post(context.Context, string, card.Notice) (card.Ref, error) {
	return card.Ref{}, card.ErrNothingToSend
}

// A Post with nothing to send leaves no card and no delivery result.
func TestNothingToSendLeavesNoCardAndNoDelivery(t *testing.T) {
	n, _ := testNotifier(t, &fakeBot{})
	n.channels = map[string]card.Poster{card.KindEmail: &nobody{}}
	n.ops = teamsOps(Team{ID: "7", Targets: map[string]string{card.KindEmail: card.EmailMembersTarget("7")}})
	sendAll(t, n, on("checkout", "firing"))
	if open := n.messages.Open(); len(open) != 0 {
		t.Errorf("open cards %v", open)
	}
	if d := n.messages.Deliveries("7"); len(d) != 0 {
		t.Errorf("deliveries %v", d)
	}
	n.TestCard(context.Background(), "7", TestModel{}, card.KindEmail)
	if d := n.messages.Deliveries("7"); len(d) != 0 {
		t.Errorf("deliveries after the test card %v", d)
	}
}

// Teams that email their members have a target of their own: the owner, an acting team and a follower are three
// destinations, never one, and two teams that list the same address keep their own members.
func TestTeamsThatEmailTheirMembersAreOneDestinationEach(t *testing.T) {
	mail := func(id string, listed ...string) Team {
		return Team{ID: id, Targets: map[string]string{card.KindEmail: strings.Join(append(listed, card.EmailMembersTarget(id)), ", ")}}
	}
	teams := []Team{mail("3"), mail("1"), mail("2"), mail("4", "oncall@x.com"), mail("5", "oncall@x.com")}
	m := ownership.Model{Owner: "3", Subscriptions: map[string]ownership.Subscription{
		"1": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"2": {Kind: ownership.KindFollowing, All: true},
		"4": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"5": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}}}}
	d := ownership.Destinations{}
	for _, tm := range teams {
		d[tm.ID] = tm.Targets
	}
	ops := opsOf(m, teams...)
	ops.Copies = func(model, entity string) []ownership.Copy {
		if !strings.EqualFold(model, notifytest.ShopID) {
			return nil
		}
		return ownership.Copies(m, d, entity)
	}
	ops.OwnerTeam = func(string) string { return "3" }
	n, _ := testNotifier(t, &fakeBot{})
	n.channels[card.KindEmail] = &seen{}
	n.ops = func() Operations { return ops }
	var got []string
	for _, dst := range n.destinations(on("checkout", "firing"), nil) {
		if dst.kind == card.KindEmail {
			got = append(got, dst.team)
		}
	}
	slices.Sort(got)
	// The owner, the three acting teams (two list the same address) and the follower's copy
	if want := []string{"1", "3", "4", "5", "follow:2"}; !slices.Equal(got, want) {
		t.Errorf("email destinations for %v, want %v", got, want)
	}
}
