package healthmodels

import (
	"context"
	"slices"
	"testing"
)

// A model nested in two places opens once, at the first place the walk meets; the other place stays closed and points to it.
func TestExpandNestedOpensASharedModelOnce(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":    {ent("top", "Unhealthy"), ent("north", "Unhealthy"), ent("south", "Unhealthy")},
			"shared": {ent("shared", "Unhealthy"), ent("bad", "Unhealthy"), ent("fine", "Healthy")},
		},
		rels:  map[string][]Relationship{"top": {rel("top", "north"), rel("top", "south")}, "shared": {rel("shared", "bad"), rel("shared", "fine")}},
		nests: map[string][2]string{"top/north": {"shared", ""}, "top/south": {"shared", ""}},
	}
	for _, all := range []bool{false, true} {
		x, err := ExpandNested(context.Background(), f, "top", "", 0, all)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := keys(x), []string{"north|bad", "north|fine"}; !slices.Equal(got, want) {
			t.Fatalf("all=%v entities = %v, want %v", all, got, want)
		}
		if got := x.Shared["south"]; got != "north" || len(x.Shared) != 1 {
			t.Errorf("all=%v Shared = %v, want south -> north", all, x.Shared)
		}
	}
}

// The full copy goes to the shallowest place, not the first entity: a place one level down loses to one at the top.
func TestExpandNestedSharedModelGoesToTheShallowestPlace(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":    {ent("top", "Unhealthy"), ent("a", "Unhealthy"), ent("z", "Unhealthy")},
			"mid":    {ent("mid", "Unhealthy"), ent("inner", "Unhealthy")},
			"shared": {ent("shared", "Unhealthy"), ent("bad", "Unhealthy")},
		},
		rels:  map[string][]Relationship{"top": {rel("top", "a"), rel("top", "z")}, "mid": {rel("mid", "inner")}, "shared": {rel("shared", "bad")}},
		nests: map[string][2]string{"top/a": {"mid", ""}, "mid/inner": {"shared", ""}, "top/z": {"shared", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keys(x), []string{"a|inner", "z|bad"}; !slices.Equal(got, want) {
		t.Fatalf("entities = %v, want %v", got, want)
	}
	if x.Shared["a|inner"] != "z" {
		t.Errorf("Shared = %v, want a|inner -> z", x.Shared)
	}
}

// With a focus (the alerted entity) the full copy goes to the focus, even where another entity that nests the same model
// comes first in the list.
func TestExpandNestedSharedModelGoesToTheFocus(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":    {ent("top", "Unhealthy"), ent("y", "Unhealthy"), ent("x", "Unhealthy")},
			"shared": {ent("shared", "Unhealthy"), ent("bad", "Unhealthy")},
		},
		rels:  map[string][]Relationship{"top": {rel("top", "x"), rel("x", "y")}, "shared": {rel("shared", "bad")}},
		nests: map[string][2]string{"top/x": {"shared", ""}, "top/y": {"shared", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "x", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keys(x), []string{"x|bad"}; !slices.Equal(got, want) {
		t.Fatalf("entities = %v, want %v", got, want)
	}
	if x.Shared["y"] != "x" {
		t.Errorf("Shared = %v, want y -> x", x.Shared)
	}
}

// Another entity of the same nested model is not the same copy.
func TestExpandNestedSharedNeedsTheSameEntity(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":    {ent("top", "Unhealthy"), ent("a", "Unhealthy"), ent("b", "Unhealthy")},
			"shared": {ent("shared", "Unhealthy"), ent("x", "Unhealthy"), ent("y", "Unhealthy")},
		},
		rels:  map[string][]Relationship{"top": {rel("top", "a"), rel("top", "b")}, "shared": {rel("shared", "x"), rel("shared", "y")}},
		nests: map[string][2]string{"top/a": {"shared", "x"}, "top/b": {"shared", "y"}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, false)
	if err != nil || len(x.Shared) != 0 {
		t.Fatalf("Shared = %v, %v", x.Shared, err)
	}
}
