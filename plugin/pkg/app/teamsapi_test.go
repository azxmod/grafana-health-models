package app

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// The datasource asks whether a user may acknowledge a model's alerts: members of the owner team or of a team
// subscribed (Assigned) to some of its entities; nobody else asks.
func TestOwnersAndActTeamsAcknowledgeTheirModelsAlerts(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstance(t)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	if _, err := a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/pay": {}, "custom/shop": {}}
		pay, shop := cur.Models["custom/pay"], cur.Models["custom/shop"]
		pay.Owner = "1"
		shop.Owner, shop.Subscriptions = "3", ownership.Assigned(map[string][]string{"2": {"storage"}})
		cur.Models["custom/pay"], cur.Models["custom/shop"] = pay, shop
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	ask := func(login, query string) string {
		w := httptest.NewRecorder()
		a.teams.HandleAckAccess(w, as(httptest.NewRequest(http.MethodGet, "/access/acknowledge?"+query, nil), login, "Viewer"))
		return strings.TrimSpace(w.Body.String())
	}
	const ds = "sa-1-extsvc-azxmod-healthmodels-datasource"
	for q, want := range map[string]string{
		"login=bob&model=custom/pay":   `{"allowed":true}`,
		"login=bob&model=custom/Pay":   `{"allowed":true}`,
		"login=erin&model=custom/shop": `{"allowed":true}`,
		"login=bob&model=custom/shop":  `{"allowed":false}`,
		"login=bob&model=custom/other": `{"allowed":false}`,
	} {
		if got := ask(ds, q); got != want {
			t.Errorf("%s: %s, want %s", q, got, want)
		}
	}
	if got := ask("bob", "login=bob&model=custom/pay"); !strings.Contains(got, "Only the datasource") {
		t.Errorf("a user asked: %s", got)
	}
}
