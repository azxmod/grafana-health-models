package graphlayout

import (
	"math"
	"testing"
)

// Two neighbors each nest a group of four cards in several rows: each group is one block centered under its entity,
// and no card of the other group (or of the model) is inside its box.
func TestNestedGroupsAreBoxes(t *testing.T) {
	nodes := []Node{{ID: "root"}, {ID: "a"}, {ID: "b"},
		{ID: "a|1"}, {ID: "a|2"}, {ID: "a|3"}, {ID: "a|4"},
		{ID: "b|1"}, {ID: "b|2"}, {ID: "b|3"}, {ID: "b|4"}}
	edges := []Edge{{"root", "a"}, {"root", "b"},
		{"a", "a|1"}, {"a|1", "a|2"}, {"a|1", "a|3"}, {"a|2", "a|4"},
		{"b", "b|1"}, {"b|1", "b|2"}, {"b|1", "b|3"}, {"b|3", "b|4"}}
	o := withPathOrigins(PanelOptions(), nodes)
	l := Graph(nodes, edges, o)
	at := map[string]PositionedNode{}
	for _, n := range l.Nodes {
		at[n.ID] = n
	}
	for _, key := range []string{"a", "b"} {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, id := range []string{key + "|1", key + "|2", key + "|3", key + "|4"} {
			lo, hi = math.Min(lo, at[id].X), math.Max(hi, at[id].X)
		}
		if d := math.Abs((lo+hi)/2 - at[key].X); d > 1 {
			t.Errorf("the group of %s is %v off its card", key, d)
		}
		for _, n := range l.Nodes {
			if n.ID[0] != key[0] && n.ID != "root" && n.Y >= at[key+"|1"].Y && n.X > lo-o.CardWidth/2 && n.X < hi+o.CardWidth/2 {
				t.Errorf("%s is inside the box of the group of %s", n.ID, key)
			}
		}
	}
}
