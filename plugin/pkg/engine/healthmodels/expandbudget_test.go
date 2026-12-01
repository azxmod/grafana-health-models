package healthmodels

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

// A model too big for the budget is one "+N more" card at its first place, and the other places are shared with that
// card, so the keys are the same on every read.
func TestExpandNestedSharesAModelThatDidNotFit(t *testing.T) {
	big := []Entity{ent("big", "Unhealthy")}
	var bigRels []Relationship
	for i := range MaxExpandedEntities + 1 {
		name := fmt.Sprintf("e%d", i)
		big = append(big, ent(name, "Unhealthy"))
		bigRels = append(bigRels, rel("big", name))
	}
	f := fakeModels{
		entities: map[string][]Entity{"top": {ent("top", "Unhealthy"), ent("a", "Unhealthy"), ent("b", "Unhealthy")}, "big": big},
		rels:     map[string][]Relationship{"top": {rel("top", "a"), rel("top", "b")}, "big": bigRels},
		nests:    map[string][2]string{"top/a": {"big", ""}, "top/b": {"big", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Entities) != 1 || x.Entities[0].More == 0 || x.Entities[0].Parent != "a" {
		t.Fatalf("entities = %v, want one +N more card under a", keys(x))
	}
	if x.Shared["b"] != "a" || len(x.Shared) != 1 {
		t.Errorf("Shared = %v, want b -> a", x.Shared)
	}
}

// With all, the expansion stops at the budget: the model nested twice that no longer fits is one "+N more" card, and
// the levels above stay open.
func TestExpandNestedAllStopsAtTheBudget(t *testing.T) {
	leaf := []Entity{ent("leaf", "Healthy")}
	var leafRels []Relationship
	for i := range 399 {
		name := fmt.Sprintf("e%d", i)
		leaf = append(leaf, ent(name, "Healthy"))
		leafRels = append(leafRels, rel("leaf", name))
	}
	f := fakeModels{
		entities: map[string][]Entity{
			"top":  {ent("top", "Healthy"), ent("a", "Healthy")},
			"mid":  {ent("mid", "Healthy"), ent("x", "Healthy"), ent("y", "Healthy")},
			"leaf": leaf, "leaf2": leaf,
		},
		rels: map[string][]Relationship{
			"top": {rel("top", "a")}, "mid": {rel("mid", "x"), rel("mid", "y")}, "leaf": leafRels, "leaf2": leafRels,
		},
		// two leaf models are nested under mid, which is nested under top (one model nested twice opens once)
		nests: map[string][2]string{"top/a": {"mid", ""}, "mid/x": {"leaf", ""}, "mid/y": {"leaf2", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Entities) > MaxExpandedEntities+2 {
		t.Errorf("%d entities, over the budget %d", len(x.Entities), MaxExpandedEntities)
	}
	more := 0
	for _, e := range x.Entities {
		if e.More > 0 {
			more++
			if !IsMoreKey(e.Key) || e.Entity.Name != "" {
				t.Errorf("the +N more card %q stands for an entity", e.Key)
			}
		}
	}
	if more != 1 {
		t.Errorf("%d +N more cards, want one (the second leaf)", more)
	}
	k := keys(x)
	if !slices.Contains(k, "a|x") || !slices.Contains(k, "a|y") {
		t.Errorf("the level above the budget was closed")
	}
}
