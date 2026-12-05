package healthmodels

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func ent(name, state string) Entity {
	var e Entity
	e.Name, e.Properties.HealthState = name, state
	return e
}

func rel(parent, child string) Relationship {
	var r Relationship
	r.Properties.ParentEntityName, r.Properties.ChildEntityName = parent, child
	return r
}

type fakeModels struct {
	entities map[string][]Entity
	rels     map[string][]Relationship
	nests    map[string][2]string // "<model>/<entity>" to model, entity
}

func (f fakeModels) Entities(_ context.Context, id string) ([]Entity, error) {
	if e, ok := f.entities[id]; ok {
		return e, nil
	}
	return nil, fmt.Errorf("no model %s", id)
}
func (f fakeModels) Relationships(_ context.Context, id string) ([]Relationship, error) {
	return f.rels[id], nil
}
func (f fakeModels) NestedModel(id string, e Entity) (string, string) {
	n := f.nests[id+"/"+e.Name]
	return n[0], n[1]
}
func (f fakeModels) ModelName(id string) string { return id }

func keys(x Expansion) []string {
	var k []string
	for _, e := range x.Entities {
		k = append(k, e.Key)
	}
	slices.Sort(k)
	return k
}

func TestExpandNestedFollowsTheFailingPath(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":   {ent("top", "Unhealthy"), ent("checkout", "Unhealthy"), ent("website", "Healthy")},
			"co":    {ent("co", "Unhealthy"), ent("req", "Healthy"), ent("gw", "Unhealthy"), ent("deep", "Healthy")},
			"gw":    {ent("gw", "Unhealthy"), ent("leaf", "Unhealthy"), ent("ok", "Healthy")},
			"sound": {ent("sound", "Healthy")},
		},
		rels: map[string][]Relationship{
			"top": {rel("top", "checkout"), rel("top", "website")},
			"co":  {rel("co", "req"), rel("co", "gw"), rel("co", "deep")},
			"gw":  {rel("gw", "leaf"), rel("gw", "ok")},
		},
		nests: map[string][2]string{"top/checkout": {"co", ""}, "top/website": {"sound", ""}, "co/gw": {"gw", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"checkout|deep", "checkout|gw", "checkout|gw|leaf", "checkout|gw|ok", "checkout|req"}
	if got := keys(x); !slices.Equal(got, want) {
		t.Fatalf("entities = %v, want %v", got, want)
	}
	if !slices.Contains(x.Edges, ExpandedEdge{"checkout|gw", "checkout|gw|leaf"}) || !slices.Contains(x.Edges, ExpandedEdge{"checkout", "checkout|gw"}) {
		t.Errorf("edges = %v", x.Edges)
	}
	// Each entity says the nesting entity it was opened under
	parent := map[string]string{}
	for _, e := range x.Entities {
		parent[e.Key] = e.Parent
	}
	if parent["checkout|gw|leaf"] != "checkout|gw" || parent["checkout|req"] != "checkout" {
		t.Errorf("parents = %v", parent)
	}
	// Focused where nothing fails below
	if x, _ = ExpandNested(context.Background(), f, "top", "website", 0, false); len(x.Entities) != 0 {
		t.Errorf("expanded below a healthy focus: %v", keys(x))
	}
}

func TestExpandNestedIsCycleSafeAndLimited(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{"a": {ent("a", "Unhealthy"), ent("loop", "Unhealthy")}},
		rels:     map[string][]Relationship{"a": {rel("a", "loop")}},
		nests:    map[string][2]string{"a/loop": {"a", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "a", "", 0, false)
	if err != nil || len(x.Entities) != 0 {
		t.Fatalf("a model nested in itself was opened: %v %v", keys(x), err)
	}
	// A chain of models deeper than the limit ends in one "+N more"
	f = fakeModels{entities: map[string][]Entity{}, rels: map[string][]Relationship{}, nests: map[string][2]string{}}
	for i := range 8 {
		id, next := fmt.Sprintf("m%d", i), fmt.Sprintf("m%d", i+1)
		f.entities[id] = []Entity{ent(id, "Unhealthy"), ent("n", "Unhealthy")}
		f.rels[id] = []Relationship{rel(id, "n")}
		f.nests[id+"/n"] = [2]string{next, ""}
	}
	f.entities["m8"] = []Entity{ent("m8", "Unhealthy"), ent("bad", "Unhealthy"), ent("worse", "Unhealthy")}
	x, _ = ExpandNested(context.Background(), f, "m0", "", 0, false)
	if len(x.Entities) == 0 || x.Entities[len(x.Entities)-1].More == 0 {
		t.Fatalf("no +N more card at the end: %v", keys(x))
	}
}
