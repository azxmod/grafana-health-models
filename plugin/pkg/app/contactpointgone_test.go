package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/features/teamsettings"

	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// A contact point Grafana no longer has (deleted, or dropped from provisioning) leaves its team without an enriched
// alert rule, and the team's settings say it is gone; the team keeps the setting. A list that can't be read changes
// nothing.
func TestAContactPointThatIsGoneEndsTheRuleAndShowsOnTheTeam(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	a.grafana = grafana.NewClient(contactPointServer(t).URL, "sa", http.DefaultClient) // has Mail and Hook
	a.teams.Grafana = a.grafana
	if _, err := a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"1": {ContactPoint: "Enriched email"}, "2": {ContactPoint: "Mail"}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}

	teams := a.enrichedTeams(t.Context())
	if len(teams) != 1 || teams[0].ID != "2" {
		t.Errorf("rules for %+v; want the team whose contact point exists only", teams)
	}
	shown := func(id string) operations.TeamShown {
		r := httptest.NewRequest(http.MethodGet, "/teams/"+id, nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		a.teams.HandleGet(w, as(r, "alice", "Viewer"))
		var rep teamsettings.Reply
		_ = json.Unmarshal(w.Body.Bytes(), &rep)
		if rep.Settings == nil {
			t.Fatalf("team %s: %d %s", id, w.Code, w.Body)
		}
		return *rep.Settings
	}
	if s := shown("1"); !s.ContactPointMissing || s.ContactPoint != "Enriched email" {
		t.Errorf("the team's settings: %+v; want the contact point kept and marked gone", s)
	}
	if s := shown("2"); s.ContactPointMissing {
		t.Errorf("a contact point that exists is marked gone: %+v", s)
	}
	r := httptest.NewRequest(http.MethodGet, "/teams", nil)
	w := httptest.NewRecorder()
	a.teams.HandleList(w, as(r, "alice", "Viewer"))
	var rows []teamsettings.Row
	_ = json.Unmarshal(w.Body.Bytes(), &rows)
	gone := map[string]bool{}
	for _, row := range rows {
		if row.Settings != nil {
			gone[row.ID] = row.Settings.ContactPointMissing
		}
	}
	if !gone["1"] || gone["2"] {
		t.Errorf("the list marks %v", gone)
	}

	// Grafana's list can't be read: nothing is dropped or marked
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	defer down.Close()
	a.grafana = grafana.NewClient(down.URL, "sa", http.DefaultClient)
	a.teams.Grafana = a.grafana
	if got := a.enrichedTeams(t.Context()); len(got) != 2 {
		t.Errorf("after a failed read: %+v; want both rules kept", got)
	}
	if s := shown("1"); s.ContactPointMissing {
		t.Errorf("marked gone after a failed read: %+v", s)
	}
}
