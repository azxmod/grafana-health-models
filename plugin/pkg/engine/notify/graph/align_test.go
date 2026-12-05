package graph

import "testing"

func TestAlignEntity(t *testing.T) {
	nodes := []GraphNode{
		{ID: "buy", State: "Healthy"},
		{ID: "buy", State: "Healthy", ModelID: "nested"},
		{ID: "root", State: "Healthy"},
	}
	got := AlignEntity(nodes, "buy", "Degraded")
	if got[0].State != "Degraded" || got[1].State != "Healthy" || got[2].State != "Healthy" {
		t.Fatalf("the model's own entity takes the alert's state, nothing else: %+v", got)
	}
	if nodes[0].State != "Healthy" {
		t.Fatal("the read nodes are not changed")
	}
	for _, c := range []struct{ entity, state string }{{"buy", "Healthy"}, {"buy", ""}, {"", "Degraded"}, {"missing", "Degraded"}} {
		if g := AlignEntity(nodes, c.entity, c.state); &g[0] != &nodes[0] {
			t.Errorf("%+v: changed", c)
		}
	}
	worse := []GraphNode{{ID: "buy", State: "Unhealthy"}}
	if AlignEntity(worse, "buy", "Degraded")[0].State != "Unhealthy" {
		t.Fatal("a worse state read stays")
	}
}
