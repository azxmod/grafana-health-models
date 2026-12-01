package graphlayout

import (
	"math"
	"testing"
)

// orderServicesShape is the model page of a model whose root has four entities, two of them nested by entities of the
// models above (a context row): one model's entity links to the first entity, two others to the second.
func orderServicesShape() ([]Node, []Edge) {
	nodes := []Node{{ID: "os"}, {ID: "baskets"}, {ID: "orders"}, {ID: "reports"}, {ID: "app"},
		{ID: "~up|g|basket-backend"}, {ID: "~up|g|order-backend"}, {ID: "~up|p|orders"}}
	edges := []Edge{{"os", "baskets"}, {"os", "orders"}, {"os", "reports"}, {"os", "app"},
		{"~up|g|basket-backend", "baskets"}, {"~up|g|order-backend", "orders"}, {"~up|p|orders", "orders"}}
	return nodes, edges
}

// A link from the models above to an entity of the model has an entry point of its own on the entity's top edge, beside
// the stem of the root's link, a lane above the root's bus (no stub below it), and keeps clear of the root's card.
func TestContextLinksIntoEntitiesHaveTheirOwnEntry(t *testing.T) {
	nodes, edges := orderServicesShape()
	at, routes := contextLayout(nodes, edges)
	o := PanelOptions()
	for _, target := range []string{"baskets", "orders"} {
		solid := routes["os>"+target]
		stem := solid.Points[len(solid.Points)-1][0]
		bus := solid.Points[1][1]
		for _, r := range routes {
			if r.Target != target || r.Source == "os" {
				continue
			}
			pts := r.Points
			if last := pts[len(pts)-1][0]; math.Abs(last-stem) < 8 || math.Abs(last-at[target].X) > o.CardWidth*0.3 {
				t.Errorf("%s>%s ends at x %v beside the stem at %v (card at %v): want its own entry on the top edge", r.Source, target, last, stem, at[target].X)
			}
			for i := 1; i < len(pts); i++ {
				a, b := pts[i-1], pts[i]
				if a[1] == b[1] && a[1] > bus {
					t.Errorf("%s>%s runs a stub at y %v below the bus at %v: %v", r.Source, target, a[1], bus, pts)
				}
				if a[1] == b[1] && a[0] != b[0] && bus-a[1] < 14 && a[1] > pts[0][1]+o.CardHeight+1 && a[1] < bus+1 {
					t.Errorf("%s>%s has its lane %v above the bus, want a lane gap (at least 14): %v", r.Source, target, bus-a[1], pts)
				}
				if a[0] == b[0] && math.Min(a[1], b[1]) < at["os"].Y && math.Max(a[1], b[1]) > at["os"].Y {
					if clear := math.Abs(a[0]-at["os"].X) - o.CardWidth/2; clear < 19.9 {
						t.Errorf("%s>%s passes the root card at %v from its edge, want 20: %v", r.Source, target, clear, pts)
					}
				}
			}
		}
	}
}

// The links of one target from different models above share one lane and one entry point, as before.
func TestContextLinksFromTwoModelsMergeAtOneEntry(t *testing.T) {
	nodes, edges := orderServicesShape()
	_, routes := contextLayout(nodes, edges)
	a, b := routes["~up|g|order-backend>orders"], routes["~up|p|orders>orders"]
	if a.Points[len(a.Points)-1] != b.Points[len(b.Points)-1] || a.Points[len(a.Points)-2] != b.Points[len(b.Points)-2] {
		t.Errorf("the two links into orders end differently: %v and %v", a.Points, b.Points)
	}
}
