package models

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/db/dbtest"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// Maintenance and acknowledging: the owner's members for the model and every alert, an Assigned team's members
// for their entities.
func TestMembersActOnTheirModelsAndEntities(t *testing.T) {
	a := &API{Ops: operations.New(state.OpenUnlocked(state.Use(dbtest.DB(t))), nil), Access: accesstest.Access()}
	if _, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/shop": {}}
		s := cur.Models["custom/shop"]
		s.Owner, s.Subscriptions = "1", ownership.Assigned(map[string][]string{"2": {"storage"}})
		cur.Models["custom/shop"] = s
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, c := range []struct {
		who, entity string
		want        bool
	}{{"bob", "", true}, {"bob", "web", true}, {"bob", "storage", true}, {"erin", "storage", true}, {"erin", "web", false}, {"erin", "", false}} {
		if got := a.MayMaintain(ctx, &backend.User{Login: c.who, Role: "Viewer"}, "custom/shop", c.entity); got != c.want {
			t.Errorf("%s maintains %q: %v, want %v", c.who, c.entity, got, c.want)
		}
	}
}
