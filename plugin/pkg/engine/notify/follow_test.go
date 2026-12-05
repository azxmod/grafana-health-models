package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// recBot is the fake bot keeping the notices it was given, by channel.
type recBot struct {
	*fakeBot
	posted  map[string][]card.Notice
	updated []card.Notice
}

func (b *recBot) Post(ctx context.Context, target string, n card.Notice) (card.Ref, error) {
	if b.posted == nil {
		b.posted = map[string][]card.Notice{}
	}
	b.posted[target] = append(b.posted[target], n)
	return b.fakeBot.Post(ctx, target, n)
}

func (b *recBot) Update(ctx context.Context, ref card.Ref, n card.Notice) error {
	b.updated = append(b.updated, n)
	return b.fakeBot.Update(ctx, ref, n)
}

// followOps: team 3 owns the shop model, team 2 acts on checkout, team 1 follows all entities with the filter.
func followOps(filter string) func() Operations {
	m := ownership.Model{Owner: "3", Subscriptions: map[string]ownership.Subscription{
		"2": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"1": {Kind: ownership.KindFollowing, All: true, Filter: filter},
	}}
	teams := []Team{{ID: "1", Targets: bot("19:app-a@thread.tacv2")}, {ID: "2", Targets: bot("19:app-b@thread.tacv2")},
		{ID: "3", Targets: bot("19:chan@thread.tacv2")}}
	return func() Operations {
		o := opsOf(m, teams...)
		d := ownership.Destinations{}
		for _, t := range teams {
			d[t.ID] = t.Targets
		}
		o.Copies = func(model, entity string) []ownership.Copy {
			if !strings.EqualFold(model, notifytest.ShopID) {
				return nil
			}
			return ownership.Copies(m, d, entity)
		}
		o.Owner = func(string) string { return "Platform team" }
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
}

func jsonOf(t *testing.T, n card.Notice) string {
	t.Helper()
	b, err := json.Marshal(card.AdaptiveMessage(n))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func inState(entity, status, st string) card.Payload {
	p := on(entity, status)
	p.Alerts[0].Labels["state"] = st
	return p
}

// A Following team gets a copy beside the acting card: posted in its channel, without Acknowledge, Mute and Resolve,
// saying who acts; updated in place, its thread kept, and closed by the resolve. The acting card is the Assigned team's.
func TestFollowCopyIsPostedUpdatedAndClosed(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps("")
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if got := len(f.posted["19:app-a@thread.tacv2"]); got != 1 {
		t.Fatalf("the Following team's copies posted: %d", got)
	}
	if got := len(f.posted["19:app-b@thread.tacv2"]); got != 1 {
		t.Fatalf("the Assigned team's cards posted: %d", got)
	}
	if got := len(f.posted["19:chan@thread.tacv2"]); got != 1 {
		t.Errorf("the owner's card beside the acting team's: %d", got)
	}
	cp, acting := f.posted["19:app-a@thread.tacv2"][0], f.posted["19:app-b@thread.tacv2"][0]
	if cp.Follow == nil || cp.Team != "follow:1" || acting.Follow != nil {
		t.Errorf("copy %+v, acting card %+v", cp.Follow, acting.Follow)
	}
	body := jsonOf(t, cp)
	for _, s := range []string{`"text":"Following · read-only"`, "Checkout is degraded", "Health model", "Alert in Azure"} {
		if !strings.Contains(body, s) {
			t.Errorf("the copy lacks %q: %s", s, body)
		}
	}
	for _, s := range []string{"Acknowledge", "/mute?card=", "/resolve?c="} {
		if strings.Contains(body, s) {
			t.Errorf("the copy has %q: %s", s, body)
		}
	}
	if b := jsonOf(t, acting); !strings.Contains(b, "Acknowledge") || strings.Contains(b, card.CopyLabel) {
		t.Errorf("the acting card changed: %s", b)
	}
	// The copy has its own record
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("follow:1", card.GroupKey(on("checkout", "firing"))))
	if c, ok := n.messages.Get(key); !ok || c.Resolved || c.Follow == nil {
		t.Fatalf("the copy's record: %+v %v", c, ok)
	}
	// Unhealthy: both updated in place, with one thread line each
	sendAll(t, n, inState("checkout", "firing", "Unhealthy"))
	if f.Posts != 3 || len(f.Replies) != 3 {
		t.Errorf("posts %d, replies %d: want the three cards updated, one line each", f.Posts, len(f.Replies))
	}
	// Resolve closes the copy too
	sendAll(t, n, inState("checkout", "resolved", "Unhealthy"))
	if open := n.messages.Open(); len(open) != 0 || f.Posts != 3 {
		t.Errorf("open after the resolve: %v, posts %d", open, f.Posts)
	}
}

// The model with an entity no Assigned team covers: the owner gets the card; the copy has no line about who gets it.
func TestFollowCopyHasNoLineAboutWhoActs(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps("")
	sendAll(t, n, inState("web", "firing", "Unhealthy"))
	if got := len(f.posted["19:chan@thread.tacv2"]); got != 1 {
		t.Fatalf("the owner's cards: %d", got)
	}
	if b := jsonOf(t, f.posted["19:chan@thread.tacv2"][0]); strings.Contains(b, `"text":"Owner"`) {
		t.Errorf("the owner's card: %s", b)
	}
	if b := jsonOf(t, f.posted["19:app-a@thread.tacv2"][0]); strings.Contains(b, "gets the card") || !strings.Contains(b, card.CopyLabel) {
		t.Errorf("copy: %s", b)
	}
}

// The filter decides only whether a copy starts: Unhealthy only ignores Degraded, starts on Unhealthy and then follows
// every update, down to Degraded and the resolve.
func TestFollowFilterDecidesOnlyTheStart(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps(ownership.FilterUnhealthy)
	copies := func() int { return len(f.posted["19:app-a@thread.tacv2"]) }
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if copies() != 0 {
		t.Fatal("Degraded started a copy for Unhealthy only")
	}
	sendAll(t, n, inState("checkout", "firing", "Unhealthy"))
	if copies() != 1 {
		t.Fatal("Unhealthy started no copy")
	}
	before := len(f.updated)
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if copies() != 1 || len(f.updated) != before+3 {
		t.Errorf("a drop to Degraded: copies %d, updates %d (want the copy and the two cards updated)", copies(), len(f.updated)-before)
	}
	sendAll(t, n, inState("checkout", "resolved", "Degraded"))
	if len(n.messages.Open()) != 0 {
		t.Errorf("open: %v", n.messages.Open())
	}
	// A resolve alone never starts a copy
	sendAll(t, n, inState("search", "resolved", "Unhealthy"))
	if copies() != 1 {
		t.Errorf("a resolve started a copy: %d", copies())
	}
}

// Commitments only needs the entity to be a commitment in the model's graph.
func TestFollowCommitmentsFilterReadsTheGraph(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps(ownership.FilterCommitments)
	n.graphs = func(context.Context, string) ([]graph.GraphNode, []graph.GraphEdge, error) {
		return []graph.GraphNode{{ID: "checkout", Commitment: true}, {ID: "search"}}, nil, nil
	}
	sendAll(t, n, inState("search", "firing", "Unhealthy"))
	if len(f.posted["19:app-a@thread.tacv2"]) != 0 {
		t.Error("an entity that is no commitment started a copy")
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if len(f.posted["19:app-a@thread.tacv2"]) != 1 {
		t.Error("a commitment started no copy")
	}
}

// A copy goes to the subscription's channel when it has one; a team without one gets nothing.
func TestFollowCopyChannelOverride(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	base := followOps("")
	n.ops = func() Operations {
		o := base()
		o.Copies = func(string, string) []ownership.Copy {
			return []ownership.Copy{{Team: "1", Targets: bot("19:chan@thread.tacv2"), Filter: ownership.FilterAll}}
		}
		return o
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	if len(f.posted["19:chan@thread.tacv2"]) != 1 || len(f.posted["19:app-a@thread.tacv2"]) != 0 {
		t.Errorf("posted: %v", f.PostedTo)
	}
}

// A copy survives a restart: its record is in the state, so a new notifier updates it instead of posting again.
func TestFollowCopySurvivesARestart(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, file := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	n.ops = followOps("")
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	n2 := &Notifier{channels: map[string]card.Poster{card.KindTeams: f}, messages: newRecords(file), ops: followOps("")}
	sendAll(t, n2, inState("checkout", "firing", "Unhealthy"))
	if f.Posts != 3 {
		t.Errorf("posts %d after the restart, want the three cards updated in place", f.Posts)
	}
	if c, ok := n2.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("follow:1", card.GroupKey(on("checkout", "firing"))))); !ok || c.Follow == nil {
		t.Errorf("the copy's record after the restart: %+v", c)
	}
}
