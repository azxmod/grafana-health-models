package ownership

import (
	"slices"
	"testing"
)

func TestSameRowLeavesTheCallersEntitiesInOrder(t *testing.T) {
	a := &Subscription{Kind: KindAssigned, Entities: []string{"b", "a"}}
	b := &Subscription{Kind: KindAssigned, Entities: []string{"a", "b"}}
	if !SameRow(a, b) {
		t.Error("the same entities in another order are the same row")
	}
	if !slices.Equal(a.Entities, []string{"b", "a"}) {
		t.Errorf("the caller's slice was sorted: %v", a.Entities)
	}
}
