package datasource

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// chain is three models that nest each other, every entity failing: top's "pay" nests mid, whose "gate" nests low.
type chain struct{ dstest.Source }

func failing(name string) healthmodels.Entity {
	var e healthmodels.Entity
	e.Name, e.Properties.HealthState = name, "Unhealthy"
	return e
}

func (chain) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	return map[string][]healthmodels.Entity{
		"m/top": {failing("top"), failing("pay")},
		"m/mid": {failing("mid"), failing("gate")},
		"m/low": {failing("low"), failing("queue")},
	}[id], nil
}

func (chain) Relationships(_ context.Context, id string) ([]healthmodels.Relationship, error) {
	rel := func(p, c string) healthmodels.Relationship {
		var r healthmodels.Relationship
		r.Properties.ParentEntityName, r.Properties.ChildEntityName = p, c
		return r
	}
	return map[string][]healthmodels.Relationship{
		"m/top": {rel("top", "pay")}, "m/mid": {rel("mid", "gate")}, "m/low": {rel("low", "queue")},
	}[id], nil
}

func (chain) NestedModel(e healthmodels.Entity) (string, string) {
	return map[string]string{"pay": "m/mid", "gate": "m/low"}[e.Name], ""
}

// cards are the graph query's cards by id, with their kind and parent key.
func cards(t *testing.T, q string) map[string][2]string {
	t.Helper()
	d := ds(core.Env{Sources: healthmodels.Sources{chain{dstest.Source{Prefix: "m/", Model: "x"}}}})
	r := query(t, d, q)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	id, _ := f.FieldByName("id")
	kind, _ := f.FieldByName("kind")
	parent, _ := f.FieldByName("parentKey")
	out := map[string][2]string{}
	for i := 0; i < f.Rows(); i++ {
		out[id.At(i).(string)] = [2]string{kind.At(i).(string), parent.At(i).(string)}
	}
	return out
}

// The model with a failing nested model, as the card's image reads it (expandNested failing): the nested models along
// the failing path are open, one outline each (a parent key), and the depth limit ends in a "+N more" card.
func TestFailingNestedModelsOpenInTheGraph(t *testing.T) {
	// (a nested model's root takes the nesting entity's place: pay's model shows its gate, gate's its queue)
	got := cards(t, `{"queryType":"graph","modelId":"m/top","expandNested":"failing"}`)
	if got["pay|gate"] != [2]string{"nested", "pay"} {
		t.Fatalf("the model nested by pay is not open: %v", got)
	}
	if got["pay|gate|queue"] != [2]string{"nested", "pay|gate"} {
		t.Errorf("the model nested by gate (a level deeper) is not open under it, in its own outline: %v", got)
	}
	// one level only: the model below gate ends in a "+N more" card
	got = cards(t, `{"queryType":"graph","modelId":"m/top","expandNested":"failing","nestingDepth":1}`)
	if got["pay|gate"][0] != "nested" || got["pay|gate|queue"][0] != "" {
		t.Errorf("depth 1: %v", got)
	}
	more := false
	for id, c := range got {
		more = more || (c[0] == "nested" && c[1] == "pay|gate" && id == "pay|gate|+more")
	}
	if !more {
		t.Errorf("depth 1 has no +N more card for the model below gate: %v", got)
	}
}
