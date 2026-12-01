package graph

import "testing"

func TestFailingNamesTheDeepestCause(t *testing.T) {
	nodes := []GraphNode{
		{ID: "commitments", Title: "Commitments", State: "Unhealthy"},
		{ID: "checkout", Title: "Checkout", State: "Unhealthy", NestedModel: "m1"},
		{ID: "checkout|req", Title: "Checkout requests", State: "Healthy", Model: "checkout", ModelID: "m1"},
		{ID: "checkout|gw", Title: "Gateway", State: "Unhealthy", Model: "checkout", ModelID: "m1"},
		{ID: "checkout|gw|orders", Title: "Orders", State: "Unhealthy", Model: "gateway", ModelID: "m2"},
		{ID: "checkout|gw|orders|baskets", Title: "Baskets", State: "Unhealthy", Model: "order-services", ModelID: "m3"},
		{ID: "checkout|gw|slow", Title: "Slow", State: "Degraded", Model: "gateway", ModelID: "m2"},
	}
	edges := []GraphEdge{{"commitments", "checkout"}, {"checkout", "checkout|req"}, {"checkout", "checkout|gw"},
		{"checkout|gw", "checkout|gw|orders"}, {"checkout|gw|orders", "checkout|gw|orders|baskets"}, {"checkout|gw", "checkout|gw|slow"}}
	got := Failing(nodes, edges, "checkout")
	want := "Cause: Baskets, via Gateway › Orders, and 1 more"
	if !got.Expanded || got.Cause != want {
		t.Fatalf("got %+v, want cause %q", got, want)
	}
	if len(got.Path.Ends) != 2 || got.Path.Ends["checkout|gw|slow"].State != "Degraded" || got.Path.Seen["checkout|req"].State != "Healthy" {
		t.Errorf("path %+v: want the two failing ends and every entity below", got.Path)
	}
	nodes[5].Description = "Basket store is down"
	if got := Failing(nodes, edges, "checkout"); got.Cause != "Cause: Baskets, via Gateway › Orders: Basket store is down, and 1 more" {
		t.Errorf("description missing: %q", got.Cause)
	}
}

// A model that nests nothing has a cause too: the deepest failing entity the card's depends on.
func TestFailingWithoutNesting(t *testing.T) {
	nodes := []GraphNode{{ID: "reporting", Title: "Sales reporting", State: "Degraded"}, {ID: "search", Title: "Product search", State: "Degraded"}}
	got := Failing(nodes, []GraphEdge{{"reporting", "search"}}, "reporting")
	if got.Expanded || got.Cause != "Cause: Product search" || len(got.Path.Ends) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestFailingOwnSignal(t *testing.T) {
	nodes := []GraphNode{{ID: "a", Title: "Checkout", State: "Unhealthy", Issues: "Error rate: 9 % (> 1 / > 5)\np95 latency: 2 s (> 1 / > 3)"},
		{ID: "b", Title: "Storage", State: "Healthy"}}
	got := Failing(nodes, []GraphEdge{{"a", "b"}}, "a")
	if got.Cause != "Cause: Error rate signal, and 1 more" || len(got.Path.Ends) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestFailingNothingFails(t *testing.T) {
	nodes := []GraphNode{{ID: "a", State: "Healthy"}, {ID: "b", State: "Healthy"}}
	if got := Failing(nodes, []GraphEdge{{"a", "b"}}, "a"); got.Cause != "" || len(got.Path.Ends) != 0 {
		t.Errorf("got %+v", got)
	}
}

// A name shows once on the way: the nesting entity and the nested root share one, and the card's own entity is the start.
func TestFailingCauseRepeatsNoName(t *testing.T) {
	nodes := []GraphNode{
		{ID: "chat", Title: "Chat", State: "Degraded"},
		{ID: "stock", Title: "Stock lookup", State: "Degraded"},
		{ID: "stock|stock", Title: "Stock lookup", State: "Degraded", Model: "stock-lookup", ModelID: "m1"},
		{ID: "stock|gw", Title: "Gateway", State: "Degraded", Model: "stock-lookup", ModelID: "m1"},
		{ID: "stock|gw|lookups", Title: "Lookups", State: "Degraded", Model: "search-services", ModelID: "m2"},
		{ID: "stock|gw|lookups|l", Title: "Lookups", State: "Degraded", Model: "search-services", ModelID: "m2"},
	}
	edges := []GraphEdge{{"chat", "stock"}, {"stock", "stock|stock"}, {"stock|stock", "stock|gw"}, {"stock|gw", "stock|gw|lookups"}, {"stock|gw|lookups", "stock|gw|lookups|l"}}
	if got := Failing(nodes, edges, "chat").Cause; got != "Cause: Lookups, via Stock lookup › Gateway" {
		t.Errorf("cause %q", got)
	}
}
