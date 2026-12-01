package app

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
)

// A team saves its mentions with its channel's link: the Teams team comes from the link; a bad rule is refused; the
// notifier gets the mentions.
func TestTeamSavesMentionsAndTheTeamsTeam(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	group := "0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0"
	link := "https://teams.microsoft.com/l/channel/19%3Aabc%40thread.tacv2/Alerts?groupId=" + group
	body := `{"channel":"` + link + `","mentions":[{"tag":"dGFn","name":"oncall","rules":{"Unhealthy":"once"}}]}`
	if w := putTeam(a, "1", body); w.Code != http.StatusOK {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	team := a.ops.Get().Teams["1"]
	if team.TeamsTeam != group || team.Channel != "19:abc@thread.tacv2" || len(team.Mentions) != 1 {
		t.Fatalf("stored: %+v", team)
	}
	if got := a.ops.Get().ForNotifier().Teams[0].Mentions; len(got) != 1 || got[0].Name != "oncall" {
		t.Errorf("the notifier's mentions: %+v", got)
	}
	if w := putTeam(a, "1", `{"mentions":[{"tag":"x","name":"y","rules":{"Healthy":"once"}}]}`); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Unhealthy") {
		t.Errorf("bad rule: %d %s", w.Code, w.Body)
	}
	// Another channel without a link has no known Teams team
	if w := putTeam(a, "1", `{"channel":"19:other@thread.tacv2"}`); w.Code != http.StatusOK || a.ops.Get().Teams["1"].TeamsTeam != "" {
		t.Errorf("changed channel: %d, team %q", w.Code, a.ops.Get().Teams["1"].TeamsTeam)
	}
	if w := putTeam(a, "1", `{"mentions":[]}`); w.Code != http.StatusOK || len(a.ops.Get().Teams["1"].Mentions) != 0 {
		t.Errorf("clear: %d %s", w.Code, w.Body)
	}
}
