package healthmodels

import (
	"context"
	"slices"
	"testing"
)

// An entity that references an entity below the nested model's root gets that entity as a card under it.
func TestExpandNestedShowsTheReferencedEntity(t *testing.T) {
	f := fakeModels{
		entities: map[string][]Entity{"top": {ent("top", "Unhealthy"), ent("basket", "Unhealthy")}, "orders": {ent("orders", "Unhealthy"), ent("baskets", "Unhealthy"), ent("other", "Healthy")}},
		rels:     map[string][]Relationship{"top": {rel("top", "basket")}, "orders": {rel("orders", "baskets"), rel("orders", "other")}},
		nests:    map[string][2]string{"top/basket": {"orders", "baskets"}},
	}
	x, err := ExpandNested(context.Background(), f, "top", "", 0, false)
	if err != nil || !slices.Equal(keys(x), []string{"basket|baskets"}) || x.Edges[0] != (ExpandedEdge{"basket", "basket|baskets"}) {
		t.Fatalf("got %v %v %v", keys(x), x.Edges, err)
	}
}
