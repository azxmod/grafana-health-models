package healthmodels

import (
	"context"
	"slices"
	"testing"
)

// look is a lookup over fake models: "<model>/<entity>" to the model it nests, "" for none.
func lookIn(entities map[string][]string, nests map[string]string) func(model, name string) (bool, string) {
	return func(model, name string) (bool, string) {
		return slices.Contains(entities[model], name), nests[model+"/"+name]
	}
}

// A key is read against the models' entity names, so names with the separator work at every level: the whole rest first
// (an entity of the model itself wins), then the longest prefix that is an entity nesting a model.
func TestResolveKeyReadsNamesNotBars(t *testing.T) {
	entities := map[string][]string{
		"top": {"top|root", "a|b", "plain", "a"},
		"mid": {"c|d", "x"},
		"low": {"e|f", "a|b|x"},
	}
	nests := map[string]string{"top/a|b": "mid", "mid/c|d": "low", "top/a": "mid"}
	look := lookIn(entities, nests)
	for _, c := range []struct {
		key, model, name string
		ok               bool
	}{
		{"plain", "top", "plain", true},
		{"top|root", "top", "top|root", true}, // an entity of the model itself, whose name has the bar
		{"a|b|x", "mid", "x", true},           // a|b nests mid ("a" nests mid too, and "b|x" is no entity of it: the longer prefix is tried first)
		{"a|b|c|d|e|f", "low", "e|f", true},   // three levels, a bar in every name
		{"a|b|c|d|a|b|x", "low", "a|b|x", true},
		{"plain|x", "", "", false}, // plain nests no model
		{"a|b|+more", "", "", false},
	} {
		model, name, ok := ResolveKey("top", c.key, look, nil)
		if model != c.model || name != c.name || ok != c.ok {
			t.Errorf("ResolveKey(%q) = %q, %q, %v; want %q, %q, %v", c.key, model, name, ok, c.model, c.name, c.ok)
		}
	}
	if !IsMoreKey(MoreKey("a|b")) || IsMoreKey("a|b") {
		t.Error("IsMoreKey")
	}
}

// ExpandNested keys entities with bars in their names, and every key resolves back to the entity it came from.
func TestExpandNestedKeysNamesWithBars(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top": {ent("top", "Unhealthy"), ent("a|b", "Unhealthy")},
			"mid": {ent("mid", "Unhealthy"), ent("c|d", "Unhealthy"), ent("x|y", "Unhealthy")},
			"low": {ent("low", "Unhealthy"), ent("e|f", "Unhealthy")},
		},
		rels: map[string][]Relationship{
			"top": {rel("top", "a|b")},
			"mid": {rel("mid", "c|d"), rel("mid", "x|y")},
			"low": {rel("low", "e|f")},
		},
		nests: map[string][2]string{"top/a|b": {"mid", ""}, "mid/c|d": {"low", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a|b|c|d", "a|b|c|d|e|f", "a|b|x|y"}
	if got := keys(x); !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	look := func(model, name string) (bool, string) {
		for _, e := range f.entities[model] {
			if e.Name == name {
				return true, f.nests[model+"/"+name][0]
			}
		}
		return false, ""
	}
	for _, e := range x.Entities {
		model, name, ok := ResolveKey("top", e.Key, look, nil)
		if !ok || model != e.ModelID || name != e.Entity.Name {
			t.Errorf("%q resolves to %q, %q, %v; want %q, %q", e.Key, model, name, ok, e.ModelID, e.Entity.Name)
		}
		if e.Depth == 0 || e.Top != "a|b" {
			t.Errorf("%q has depth %d under %q, want a depth and the top a|b", e.Key, e.Depth, e.Top)
		}
	}
}

// The model's own entity "a|b" and the entity b of the model that its entity a nests would both be keyed "a|b": the
// later one gets a longer separator, and each key leads to its own entity.
func TestExpandNestedKeepsKeysApart(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":   {ent("top", "Unhealthy"), ent("a|b", "Unhealthy"), ent("a", "Unhealthy")},
			"inner": {ent("inner", "Unhealthy"), ent("b", "Unhealthy")},
		},
		rels: map[string][]Relationship{
			"top":   {rel("top", "a|b"), rel("top", "a")},
			"inner": {rel("inner", "b")},
		},
		nests: map[string][2]string{"top/a": {"inner", ""}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keys(x), []string{"a||b"}; !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v (a|b is the model's own entity)", got, want)
	}
	look := func(model, name string) (bool, string) {
		for _, e := range f.entities[model] {
			if e.Name == name {
				return true, f.nests[model+"/"+name][0]
			}
		}
		return false, ""
	}
	if m, n, ok := ResolveKey("top", "a|b", look, nil); !ok || m != "top" || n != "a|b" {
		t.Errorf("a|b = %q %q %v, want the model's own entity", m, n, ok)
	}
	if m, n, ok := ResolveKey("top", "a||b", look, nil); !ok || m != "inner" || n != "b" {
		t.Errorf("a||b = %q %q %v, want b of inner", m, n, ok)
	}
	if x.Entities[0].Parent != "a" || x.Entities[0].Entity.Name != "b" {
		t.Errorf("the card is %+v", x.Entities[0])
	}
}
