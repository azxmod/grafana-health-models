package operations

import (
	"reflect"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// Every kind of the operations is a kind of the state, once, and the teams come first: the order a stop between two
// documents of a change recovers from.
func TestTheOperationsKindsAreStateKindsTeamsFirst(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range opsKinds {
		if _, ok := kinds.Lookup(k.name()); !ok || seen[k.name()] {
			t.Errorf("kind %q is not a state kind, or listed twice", k.name())
		}
		seen[k.name()] = true
	}
	if opsKinds[0].name() != state.KindTeam || opsKinds[len(opsKinds)-1].name() != state.KindModel {
		t.Errorf("the order is %v; teams first and models last", opsKinds)
	}
}

// A replica decodes again only the kinds that changed: the maps of the others are the same ones.
func TestAReplicaDecodesOnlyTheKindsThatChanged(t *testing.T) {
	t.Cleanup(state.SetReloadEvery(0))
	d := statetest.DB(t)
	writer := New(state.OpenUnlocked(state.Use(d)), nil)
	replica := New(state.Open(state.Use(d)), nil) // never runs: doesn't hold
	set := func(f func(cur Ops)) {
		t.Helper()
		if _, err := writer.Change(func(cur Ops) (Ops, error) { f(cur); return cur, nil }); err != nil {
			t.Fatal(err)
		}
	}
	set(func(cur Ops) {
		cur.Teams["1"] = Team{Channel: "19:a@x"}
		cur.Models["m"] = subscribed("1")
	})
	first := replica.Get()
	if len(first.Teams) != 1 || len(first.Models) != 1 || first.Rev(state.KindModel, "m") == 0 {
		t.Fatalf("the replica reads %d teams, %d models", len(first.Teams), len(first.Models))
	}
	set(func(cur Ops) { cur.Models["m2"] = subscribed("1") })
	second := replica.Get()
	if len(second.Models) != 2 || second.Rev(state.KindModel, "m2") <= first.Rev(state.KindModel, "m") {
		t.Fatalf("the replica reads %d models after a change", len(second.Models))
	}
	if reflect.ValueOf(second.Teams).Pointer() != reflect.ValueOf(first.Teams).Pointer() {
		t.Error("the teams were decoded again though only a model changed")
	}
	if reflect.ValueOf(second.Models).Pointer() == reflect.ValueOf(first.Models).Pointer() {
		t.Error("the models were not decoded again")
	}
	// Nothing changed: the same copy
	if third := replica.Get(); reflect.ValueOf(third.Models).Pointer() != reflect.ValueOf(second.Models).Pointer() {
		t.Error("the models were decoded again with nothing changed")
	}
}
