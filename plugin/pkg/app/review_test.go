package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

type emptyTeams struct{}

func (emptyTeams) Teams(context.Context) ([]grafana.Team, error)                    { return nil, nil }
func (emptyTeams) TeamMembers(context.Context, int64) ([]grafana.TeamMember, error) { return nil, nil }

type brokenTeams struct{ emptyTeams }

func (brokenTeams) Teams(context.Context) ([]grafana.Team, error) {
	return nil, context.DeadlineExceeded
}

// An empty or unreadable list of Grafana's teams is not read as every team gone.
func TestTeamsAreNotPrunedOnAnEmptyOrIncompleteRead(t *testing.T) {
	m := newModelApi(t)
	on := true
	if _, err := m.a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/shop": {}}
		s := cur.Models["custom/shop"]
		s.Owner, s.Notifications = "1", &on
		cur.Models["custom/shop"] = s
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	for name, dir := range map[string]access.Directory{"empty": emptyTeams{}, "broken": brokenTeams{}} {
		m.a.access = access.NewFrom(dir)
		m.a.teams.Prune(t.Context())
		if got := m.a.ops.Get().ModelOf("custom/shop"); got.Owner != "1" || len(m.a.ops.Get().Teams) != 2 {
			t.Errorf("%s: pruned: %+v", name, got)
		}
	}
}

// A take for a team Grafana lacks is refused; Set to the current owner leaves notifications on; a release can't land
// on a model an Admin gave to another team in the meantime.
func TestOwnerActionsCheckTheModelAsItIsWhenTheyApply(t *testing.T) {
	m := newModelApi(t)
	if code, _ := m.owner("root", "Admin", "custom/shop", `{"action":"take","team":"99"}`); code != http.StatusForbidden && code != http.StatusNotFound {
		t.Errorf("take for a team that doesn't exist: %d", code)
	}
	m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"1"}`)
	m.put("root", "Admin", "custom/shop", `{"notifications":true}`)
	if code, rep := m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"1"}`); code != http.StatusOK || rep.Settings.Notifications == nil || !*rep.Settings.Notifications {
		t.Errorf("set to the current owner turned notifications off: %d %+v", code, rep)
	}
	// alice (admin of team 1) releases while the model has been given to team 2: refused under the lock
	m.owner("root", "Admin", "custom/shop", `{"action":"set","team":"2"}`)
	if code, _ := m.owner("alice", "Viewer", "custom/shop", `{"action":"release"}`); code != http.StatusForbidden {
		t.Errorf("release by the old owner's admin: %d", code)
	}
	if code, _ := m.put("alice", "Viewer", "custom/shop", `{"alertsSource":"grafana"}`); code != http.StatusForbidden {
		t.Errorf("a settings save by the old owner's admin: %d", code)
	}
	if now(m).ModelOf("custom/shop").Owner != "2" {
		t.Error("the model changed hands")
	}
}
