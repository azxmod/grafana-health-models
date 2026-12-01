package card

import (
	"encoding/json"
	"strings"
	"testing"
)

// Each team's card links to its own mute; team "" is the group itself.
func TestTheMuteLinkNamesTheCardsTeam(t *testing.T) {
	g := "/subscriptions/0/m|checkout"
	if TeamGroup("", g) != g {
		t.Errorf("team \"\": %q", TeamGroup("", g))
	}
	for _, team := range []string{"", "12"} {
		if got, base := SplitTeamGroup(TeamGroup(team, g)); got != team || base != g {
			t.Errorf("split %q: %q %q", TeamGroup(team, g), got, base)
		}
	}
	p := Payload{Status: "firing", ExternalURL: "http://grafana/", Alerts: []Alert{{Status: "firing", Labels: map[string]string{
		"alertname": "Health model alert", "model": "shop", "model_id": "/subscriptions/0/m", "entity": "checkout",
		"commitment": "Checkout", "state": "Unhealthy"}}}}
	b, _ := json.Marshal(AdaptiveMessage(Notice{Payload: p, Team: "12"}))
	if !strings.Contains(string(b), MuteKey(TeamGroup("12", GroupKey(p)))) || strings.Contains(string(b), MuteKey(GroupKey(p))) {
		t.Errorf("the card's Mute link isn't team 12's: %s", b)
	}
}
