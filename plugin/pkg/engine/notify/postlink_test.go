package notify

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The posted event carries the message link the channel gave, and the card's own team's space reaches the channel: for
// the acting team and for a Following copy alike. A channel without a link (a Workflow link) leaves the event without one.
func TestPostedEventCarriesTheMessageLink(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	mem := &alertevents.Memory{}
	n.events = mem
	m := ownership.Model{Owner: "3", Subscriptions: map[string]ownership.Subscription{
		"2": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}},
		"1": {Kind: ownership.KindFollowing, All: true},
	}}
	teams := []Team{{ID: "1", Targets: bot("19:app-a@thread.tacv2"), Spaces: map[string]string{card.KindTeams: "group-a"}},
		{ID: "2", Targets: bot("19:app-b@thread.tacv2"), Spaces: map[string]string{card.KindTeams: "group-b"}}, {ID: "3", Targets: bot("19:chan@thread.tacv2")}}
	d := ownership.Destinations{}
	for _, tm := range teams {
		d[tm.ID] = tm.Targets
	}
	n.ops = func() Operations {
		o := opsOf(m, teams...)
		o.Copies = func(model, entity string) []ownership.Copy { return ownership.Copies(m, d, entity) }
		return o
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	for target, space := range map[string]string{"19:app-a@thread.tacv2": "group-a", "19:app-b@thread.tacv2": "group-b"} {
		posted := f.posted[target]
		if len(posted) != 1 || posted[0].Space != space {
			t.Errorf("%s: space of the post %+v, want %q", target, posted, space)
		}
	}
	spaces := map[string]bool{}
	for _, e := range of(mem, alertevents.Posted) {
		l, _ := e.Detail["link"].(string)
		spaces[strings.TrimPrefix(l[strings.Index(l, "?space=")+1:], "space=")] = strings.HasPrefix(l, "https://chat.example/m/")
	}
	if !spaces["group-a"] || !spaces["group-b"] {
		t.Errorf("the posted events' links: %v", spaces)
	}
}

// An event of a post with no link has no link key.
func TestPostedEventWithoutALinkHasNone(t *testing.T) {
	f := &notifytest.PostOnly{}
	n, _ := testNotifier(t, &fakeBot{})
	n.channels = map[string]card.Poster{card.KindWorkflow: f}
	mem := &alertevents.Memory{}
	n.events = mem
	n.ops = func() Operations {
		return Operations{Notifications: true, Teams: []Team{{Targets: map[string]string{card.KindWorkflow: "https://example.invalid/hook"}}}}
	}
	sendAll(t, n, notifytest.On("checkout", "firing", "Degraded"))
	posted := of(mem, alertevents.Posted)
	if len(posted) != 1 {
		t.Fatalf("posted events: %d", len(posted))
	}
	if _, has := posted[0].Detail["link"]; has {
		t.Errorf("a post without a link: %+v", posted[0].Detail)
	}
}

// A model subscription's own channel replaces the team's: the team's space (its channel's group) says nothing about it,
// so the card posted there has none.
func TestSpaceIsNotGivenToASubscriptionsChannel(t *testing.T) {
	f := &recBot{fakeBot: &fakeBot{}}
	n, _ := testNotifier(t, f.fakeBot)
	n.channels[card.KindTeams] = f
	m := ownership.Model{Owner: "3", Subscriptions: map[string]ownership.Subscription{
		"2": {Kind: ownership.KindAssigned, Entities: []string{"checkout"}, Channel: "19:app-a@thread.tacv2"},
	}}
	teams := []Team{{ID: "2", Targets: bot("19:app-b@thread.tacv2"), Spaces: map[string]string{card.KindTeams: "group-b"}},
		{ID: "3", Targets: bot("19:chan@thread.tacv2")}}
	d := ownership.Destinations{}
	for _, tm := range teams {
		d[tm.ID] = tm.Targets
	}
	n.ops = func() Operations {
		o := opsOf(m, teams...)
		o.Targets = func(model, entity string) map[string]map[string]string {
			out := map[string]map[string]string{}
			for _, r := range ownership.Route(m, d, entity) {
				out[r.Team] = r.Targets
			}
			return out
		}
		return o
	}
	sendAll(t, n, inState("checkout", "firing", "Degraded"))
	posted := f.posted["19:app-a@thread.tacv2"]
	if len(posted) != 1 || posted[0].Space != "" {
		t.Fatalf("the subscription's channel got %+v, want one post with no space", posted)
	}
	if got := n.spaceOf("2", card.KindTeams, "19:app-b@thread.tacv2"); got != "group-b" {
		t.Errorf("the team's own channel: space %q", got)
	}
	if got := n.spaceOf("2", card.KindTeams, "19:app-a@thread.tacv2"); got != "" {
		t.Errorf("another channel: space %q", got)
	}
}

// The link stays out of the reference's JSON: the reference rides in the Resolve tokens.
func TestRefLinkIsNotStored(t *testing.T) {
	b, err := json.Marshal(card.Ref{Kind: card.KindTeams, ID: json.RawMessage(`{"a":1}`), Link: "https://chat.example/m/1"})
	if err != nil || strings.Contains(string(b), "chat.example") {
		t.Errorf("ref JSON %s, %v", b, err)
	}
}
