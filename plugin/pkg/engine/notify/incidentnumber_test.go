package notify

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// An incident has one number, whichever team's card opens it or posts it again, and a card is drawn with it.
func TestIncidentNumberIsOnTheCardsOfOneIncident(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	one := Team{ID: "1", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}}
	two := Team{ID: "2", Targets: map[string]string{card.KindTeams: "19:app-b@thread.tacv2"}}
	n.ops = teamsOps(one)
	p := notifytest.On("checkout", "firing", "Degraded")
	sendAll(t, n, p)
	n.ops = teamsOps(one, two)
	sendAll(t, n, notifytest.On("checkout", "firing", "Unhealthy"))

	a, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("1", card.GroupKey(p))))
	b, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("2", card.GroupKey(p))))
	if a.Timeline == nil || b.Timeline == nil || a.Timeline.Number == 0 || a.Timeline.Number != b.Timeline.Number {
		t.Fatalf("numbers: %+v, %+v", a.Timeline, b.Timeline)
	}
	key := records.CardKeyOf(card.KindTeams, card.TeamGroup("1", card.GroupKey(p)))
	if got := n.draw(key, a, card.Notice{Payload: *a.Payload}).IncidentNumber; got != a.Timeline.Number {
		t.Errorf("the card is drawn with %d, want %d", got, a.Timeline.Number)
	}
	// Another entity's incident is the next number
	sendAll(t, n, notifytest.On("search", "firing", "Degraded"))
	c, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("1", card.GroupKey(notifytest.On("search", "firing", "Degraded")))))
	if c.Timeline == nil || c.Timeline.Number <= a.Timeline.Number {
		t.Errorf("the next incident's number: %+v", c.Timeline)
	}
}
