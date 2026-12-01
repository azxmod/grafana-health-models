package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// A team with only a contact point can receive: it is routed, gets Following copies, and its target is the contact point
// (kind enriched), besides a channel if it has one; the Teams card's contact point isn't one a team may pick.
func TestAContactPointAloneLetsATeamReceive(t *testing.T) {
	ops := operations.Ops{Teams: map[string]operations.Team{
		"1": {ContactPoint: "Mail"},
		"2": {Channel: "19:p@thread.tacv2", ContactPoint: "Hook"},
		"3": {DefaultModels: []string{"custom/shop"}}}}
	n := ops.ForNotifier()
	if len(n.Teams) != 2 || n.Teams[0].Targets[card.KindEnriched] != "Mail" || len(n.Teams[0].Targets) != 1 ||
		n.Teams[1].Targets[card.KindTeams] == "" || n.Teams[1].Targets[card.KindEnriched] != "Hook" {
		t.Errorf("notifier's teams: %+v", n.Teams)
	}
	if d := ops.Destinations(); !d.CanReceive("1") || d.CanReceive("3") {
		t.Errorf("destinations: %v", d)
	}
}

// The team's admins and org Admins set and clear the contact point; a save of the channel alone leaves it; the change
// is recorded; the rule follows (the sync loop is woken).
func TestTheContactPointIsSavedLeftAloneAndCleared(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	a.grafana = grafana.NewClient(contactPointServer(t).URL, "sa", http.DefaultClient)
	a.teams.Grafana = a.grafana
	put := func(login, role, id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPut, "/teams/"+id, strings.NewReader(body))
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		a.teams.HandlePut(w, as(r, login, role))
		return w
	}
	if w := put("bob", "Editor", "1", `{"contactPoint":"Mail"}`); w.Code != http.StatusForbidden {
		t.Errorf("a member saved: %d", w.Code)
	}
	if w := put("alice", "Viewer", "1", `{"contactPoint":"`+ids.CardContactPoint+`"}`); w.Code != http.StatusBadRequest {
		t.Errorf("the Teams card's contact point: %d %s", w.Code, w.Body)
	}
	if w := put("alice", "Viewer", "1", `{"contactPoint":"Nope"}`); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "no contact point named") {
		t.Errorf("a contact point Grafana doesn't have: %d %s", w.Code, w.Body)
	}
	w := put("alice", "Viewer", "1", `{"contactPoint":"Mail"}`)
	var rep teamsettings.Reply
	_ = json.Unmarshal(w.Body.Bytes(), &rep)
	if w.Code != http.StatusOK || rep.Settings == nil || rep.Settings.ContactPoint != "Mail" ||
		rep.Settings.LastChange == nil || rep.Settings.LastChange.What != "contact point" || rep.Settings.LastChange.By != "alice" {
		t.Fatalf("set: %d %s", w.Code, w.Body)
	}
	if len(a.kick) != 1 {
		t.Error("the sync loop wasn't woken")
	}
	if w := put("alice", "Viewer", "1", `{"channel":"19:a@thread.tacv2"}`); w.Code != http.StatusOK || a.ops.Get().Teams["1"].ContactPoint != "Mail" {
		t.Errorf("a save of the channel lost the contact point: %d %+v", w.Code, a.ops.Get().Teams["1"])
	}
	if w := put("root", "Admin", "1", `{"channel":"19:a@thread.tacv2","contactPoint":""}`); w.Code != http.StatusOK || a.ops.Get().Teams["1"].ContactPoint != "" ||
		!strings.Contains(w.Body.String(), "contact point removed") {
		t.Errorf("cleared: %d %s", w.Code, w.Body)
	}
}

// contactPointServer is Grafana's contact point list: Mail and Hook.
func contactPointServer(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"name":"Mail"},{"name":"Hook"}]`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A team's name falls back to the last one read, not to "team <id>", when Grafana's teams can't be read.
func TestTeamNameKeepsTheLastRead(t *testing.T) {
	a := &App{access: accesstest.Access()}
	if got := a.teamName(t.Context(), "1"); got != "Application team" {
		t.Fatalf("name = %q", got)
	}
	a.access = access.NewFrom(failingTeams{})
	if got := a.teamName(t.Context(), "1"); got != "Application team" {
		t.Errorf("after a failed read: %q; want the last name", got)
	}
	if got := a.teamName(t.Context(), "9"); got != "team 9" {
		t.Errorf("never read: %q", got)
	}
}

type failingTeams struct{ accesstest.TeamList }

func (failingTeams) Teams(context.Context) ([]grafana.Team, error) { return nil, errors.New("down") }

// The rules are made for the teams with a contact point, sorted by ID.
func TestEnrichedTeamsAreTheOnesWithAContactPoint(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	_, _ = a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"2": {ContactPoint: "Hook"}, "1": {ContactPoint: "Mail"}, "3": {Channel: "19:x@thread.tacv2"}}
		return cur, nil
	})
	got := a.enrichedTeams(t.Context())
	if len(got) != 2 || got[0].ID != "1" || got[0].Name != "Application team" || got[0].ContactPoint != "Mail" || got[1].ID != "2" {
		t.Errorf("enriched teams: %+v", got)
	}
}
