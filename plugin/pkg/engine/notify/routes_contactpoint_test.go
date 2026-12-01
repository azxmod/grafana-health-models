package notify

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// The "can't read Azure" card goes to teams with a chat only: a team with a contact point alone gets none of it.
func TestTheReadErrorCardSkipsTeamsWithOnlyAContactPoint(t *testing.T) {
	o := opsOf(ownership.Model{Owner: "9"},
		Team{ID: "1", Targets: map[string]string{card.KindEnriched: "Mail"}},
		Team{ID: "2", Targets: map[string]string{card.KindTeams: "19:b@thread.tacv2", card.KindEnriched: "Hook"}})
	errorCard := card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError"}}}}
	got := o.route(errorCard)
	if teamIDs(got) != "2" || got[0].Targets[card.KindEnriched] != "" {
		t.Errorf("error card to %s %v; want team 2 and its chat only", teamIDs(got), got)
	}
}
