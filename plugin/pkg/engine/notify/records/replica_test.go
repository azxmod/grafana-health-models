package records

import (
	"reflect"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/engine/state/statetest"
)

// A replica's Reload decodes again only the kinds of record that changed in the state.
func TestAReplicaReloadsOnlyTheRecordKindsThatChanged(t *testing.T) {
	t.Cleanup(state.SetReloadEvery(0))
	d := statetest.DB(t)
	writer := state.OpenUnlocked(state.Use(d))
	if err := writer.Batch(state.Op{Kind: state.KindCard, Key: "teams|g1", Rev: state.Any, Value: Card{Phase: "Degraded"}}); err != nil {
		t.Fatal(err)
	}
	replica := New(state.Open(state.Use(d))) // never runs: doesn't hold
	cards := func() uintptr {
		replica.mu.Lock()
		defer replica.mu.Unlock()
		return reflect.ValueOf(replica.cards).Pointer()
	}
	firstCards := cards()
	if err := writer.Batch(state.Op{Kind: state.KindIntent, Key: "i1", Rev: state.Any, Value: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	replica.Reload()
	replica.mu.Lock()
	intents := len(replica.intents)
	replica.mu.Unlock()
	if intents != 1 {
		t.Errorf("the replica has %d intents after Reload", intents)
	}
	if cards() != firstCards {
		t.Error("the cards were decoded again though only an intent changed")
	}
	if err := writer.Batch(state.Op{Kind: state.KindCard, Key: "teams|g2", Rev: state.Any, Value: Card{}}); err != nil {
		t.Fatal(err)
	}
	replica.Reload()
	if _, ok := replica.Get("teams|g2"); !ok || cards() == firstCards {
		t.Error("a new card was not read")
	}
}
