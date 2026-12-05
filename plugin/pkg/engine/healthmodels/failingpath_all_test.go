package healthmodels

import (
	"context"
	"slices"
	"testing"
)

func TestExpandNestedAllOpensHealthyNestedModelsWhole(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{
			"top":   {ent("top", "Healthy"), ent("website", "Healthy")},
			"sound": {ent("sound", "Healthy"), ent("a", "Healthy"), ent("b", "Healthy")},
		},
		rels:  map[string][]Relationship{"top": {rel("top", "website")}, "sound": {rel("sound", "a"), rel("a", "b")}},
		nests: map[string][2]string{"top/website": {"sound", ""}},
	}
	if x, _ := ExpandNested(context.Background(), f, "top", "", 0, false); len(x.Entities) != 0 {
		t.Fatalf("the failing path opened a healthy model: %v", keys(x))
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keys(x), []string{"website|a", "website|b"}; !slices.Equal(got, want) {
		t.Fatalf("entities = %v, want %v", got, want)
	}
	if !slices.Contains(x.Edges, ExpandedEdge{"website|a", "website|b"}) || !slices.Contains(x.Edges, ExpandedEdge{"website", "website|a"}) {
		t.Errorf("edges = %v", x.Edges)
	}
}
