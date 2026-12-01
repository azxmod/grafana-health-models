package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func subscribed(team string) operations.Model {
	return operations.Model{Model: ownership.Model{Owner: "1", Subscriptions: map[string]ownership.Subscription{
		team: {Kind: ownership.KindAssigned, Entities: []string{"web"}}}}}
}

// A stop after the models were written and before the team's document went: the next start finds a team nobody names
// and the pruning removes it. A stop in the other order (never written by the plugin) leaves subscriptions naming a
// team without a document, which the start-up read drops.
func TestAStopWhileRemovingATeamIsRepaired(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	t.Setenv(testStateEnv, dir)
	st := state.OpenUnlocked(state.Use(statetest.At(dir)))
	for key, v := range map[string]any{"1": operations.Team{Channel: "19:a@thread.tacv2"}, "7": operations.Team{Channel: "19:g@thread.tacv2"}} {
		if _, err := st.Put(state.KindTeam, key, v, 0); err != nil {
			t.Fatal(err)
		}
	}
	// The models are written, the team 7 document is still there (stopped between the two writes)
	if _, err := st.Put(state.KindModel, "custom/shop", subscribed("1"), 0); err != nil {
		t.Fatal(err)
	}
	// Another model still names the team 9, which has no document
	if _, err := st.Put(state.KindModel, "custom/pay", subscribed("9"), 0); err != nil {
		t.Fatal(err)
	}

	a := newInstance(t)
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	ops := a.ops.Get()
	if _, ok := ops.ModelOf("custom/pay").Subscriptions["9"]; ok {
		t.Error("the subscription of a team without a document stayed")
	}
	if _, ok := ops.ModelOf("custom/shop").Subscriptions["1"]; !ok {
		t.Error("a subscription of a team with a document was dropped")
	}
	if _, rev, _ := readDoc(t, state.OpenUnlocked(state.Use(statetest.At(dir))), state.KindModel, "custom/pay"); rev < 2 {
		t.Errorf("the repair wasn't written: rev %d", rev)
	}
	a.teams.Prune(context.Background())
	if _, ok := a.ops.Get().Teams["7"]; ok {
		t.Error("the team nobody names and Grafana lacks stayed")
	}
	if _, rev, ok := readDoc(t, state.OpenUnlocked(state.Use(statetest.At(dir))), state.KindTeam, "7"); ok || rev != 0 {
		t.Error("its document stayed on disk")
	}
}

func readDoc(t *testing.T, st *state.Store, kind, key string) (operations.Model, int64, bool) {
	t.Helper()
	var m operations.Model
	rev, ok, err := st.Get(kind, key, &m)
	if err != nil {
		t.Fatal(err)
	}
	return m, rev, ok
}
