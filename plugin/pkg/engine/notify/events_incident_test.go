package notify

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/alertevents"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// The same change on two teams' cards is one event, and a team first told at the re-fire joins the incident that is
// open (Azure raises the alert again with another severity and fired time), not a new one.
func TestAlertEventsOfTwoTeamsAreOneIncident(t *testing.T) {
	f := &fakeBot{}
	n, mem := eventsNotifier(t, f)
	one := Team{ID: "1", Targets: map[string]string{card.KindTeams: "19:chan@thread.tacv2"}}
	two := Team{ID: "2", Targets: map[string]string{card.KindTeams: "19:app-b@thread.tacv2"}}
	n.ops = teamsOps(one)
	degraded := notifytest.On("checkout", "firing", "Degraded")
	sendAll(t, n, degraded)

	n.ops = teamsOps(one, two) // a second team gets it from the re-fire on
	unhealthy := notifytest.On("checkout", "firing", "Unhealthy")
	unhealthy.Alerts[0].Labels["fired"] = "2026-10-22T09:15:00Z" // raised again, with its own fired time
	sendAll(t, n, unhealthy)

	if got := len(of(mem, alertevents.State)); got != 1 {
		t.Errorf("%d state events for one change on two cards, want 1", got)
	}
	if got := len(of(mem, alertevents.Fired)); got != 1 {
		t.Errorf("%d fired events, want 1", got)
	}
	posted := of(mem, alertevents.Posted)
	if len(posted) != 2 {
		t.Fatalf("posted %+v", posted)
	}
	for _, e := range mem.Events() {
		if !e.Fired.Equal(posted[0].Fired) {
			t.Errorf("%s event under another incident: %v, want %v", e.Kind, e.Fired, posted[0].Fired)
		}
	}
	a, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("1", card.GroupKey(degraded))))
	b, _ := n.messages.Get(records.CardKeyOf(card.KindTeams, card.TeamGroup("2", card.GroupKey(degraded))))
	if a.Timeline == nil || b.Timeline == nil || !a.Timeline.Since.Equal(b.Timeline.Since) {
		t.Errorf("the second team's card opened its own incident: %+v, %+v", a.Timeline, b.Timeline)
	}
}

// A card's Timeline link names its incident, so an old card opens its own timeline, not the group's newest.
func TestCardLinksNameTheirIncident(t *testing.T) {
	f := &fakeBot{}
	n, _ := eventsNotifier(t, f)
	sendAll(t, n, notifytest.On("checkout", "firing", "Unhealthy"))
	c, ok := n.messages.Get(records.CardKeyOf(card.KindTeams, card.GroupKey(notifytest.On("checkout", "firing", "Unhealthy"))))
	if !ok || c.Timeline == nil {
		t.Fatalf("no card with a timeline: %+v", c)
	}
	notice := n.draw("teams|"+card.GroupKey(notifytest.On("checkout", "firing", "Unhealthy")), c, card.Notice{Payload: *c.Payload})
	if !notice.Incident.Equal(c.Timeline.Since) || notice.Incident.IsZero() {
		t.Errorf("the card's incident is %v, want %v", notice.Incident, c.Timeline.Since)
	}
}
