package graph

import (
	"context"
	"fmt"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func (world) EntityResource(e healthmodels.Entity) (string, string) {
	return "", e.Properties.ResourceType
}

// foldWorld is the model front, whose entity "use" nests the entity "pool" of the model back (root back, with the child
// node of pool); pool has a resource type of its own and is Unhealthy.
func foldWorld(use healthmodels.Entity) world {
	pool := ent("pool", "Elastic pool", false, nil)
	pool.Properties.ResourceType = "Microsoft.Web/sites"
	pool.Properties.HealthState = "Unhealthy"
	return world{
		Source: dstest.Source{Prefix: "custom/", Model: "x"},
		models: []healthmodels.Model{{ID: "custom/front"}, {ID: "custom/back"}},
		ents: map[string][]healthmodels.Entity{
			"custom/front": {ent("front", "Front", false, nil), use},
			"custom/back":  {ent("back", "Back", false, nil), pool, ent("node", "Node", false, nil)},
		},
		rels: map[string][]healthmodels.Relationship{
			"custom/front": {rel("front", "use")},
			"custom/back":  {rel("back", "pool"), rel("pool", "node")},
		},
	}
}

// chainWorld: front's "use" nests mid's "mid-pool", a pure nesting entity that nests back's "pool".
func chainWorld(use, midPool healthmodels.Entity) world {
	w := foldWorld(use)
	w.models = append(w.models, healthmodels.Model{ID: "custom/mid"})
	w.ents["custom/mid"] = []healthmodels.Entity{ent("mid", "Mid", false, nil), midPool}
	w.rels["custom/mid"] = []healthmodels.Relationship{rel("mid", "mid-pool")}
	return w
}

// graphOf is the graph of model front as the view builds it for an expanded (or not) query, as rows and edges.
func graphOf(t *testing.T, w world, expand core.ExpandMode) ([]map[string]any, [][2]string) {
	t.Helper()
	ctx := context.Background()
	d := viewsOf(w)
	entities, rels := w.ents["custom/front"], w.rels["custom/front"]
	extras, pure := map[string]nodeExtras{}, map[string]bool{}
	for _, e := range entities {
		x := nodeExtras{nested: d.Opt().NestedModel("custom/front", e)}
		extras[e.Name] = x
		pure[e.Name] = pureNesting(e, x.nested, childSet(rels), "front")
	}
	frames := graphFrames("front", entities, rels, nil, nil, extras)
	if expand != "" {
		reads := newReads(d)
		d.expand(ctx, core.Query{ModelID: "custom/front", ExpandNested: expand}, frames, nil, pure, reads)
		d.foldNested(ctx, frames, pure, nil, reads)
	}
	var nodes []map[string]any
	for i := 0; i < frames[0].Rows(); i++ {
		row := map[string]any{}
		for _, f := range frames[0].Fields {
			row[f.Name] = f.At(i)
		}
		nodes = append(nodes, row)
	}
	var edges [][2]string
	for i := 0; i < frames[1].Rows(); i++ {
		edges = append(edges, [2]string{frames[1].Fields[1].At(i).(string), frames[1].Fields[2].At(i).(string)})
	}
	return nodes, edges
}

func titles(nodes []map[string]any) string {
	var out []string
	for _, n := range nodes {
		out = append(out, fmt.Sprint(n["id"], "=", n["title"]))
	}
	return fmt.Sprint(out)
}

// A nesting entity with nothing of its own and the entity it nests in the open graph are one card: the nesting entity's
// id, title and state, the nested entity's name (shows) and resource, its children below the card.
func TestFoldNestedOpenGraphIsOneCard(t *testing.T) {
	use := ent("use", "SQL elastic pool", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pool"})
	use.Properties.HealthState = "Unhealthy"
	nodes, edges := graphOf(t, foldWorld(use), core.ExpandAll)
	if got := titles(nodes); got != "[front=Front use=SQL elastic pool use|node=Node]" {
		t.Fatalf("cards %s", got)
	}
	u := nodes[1]
	if u["state"] != "Unhealthy" || u["shows"] != "Elastic pool" || u["folds"] != "use|pool" || u["resourceType"] != "App Service" || u["nestedModel"] != "custom/back" || u["nestedEntity"] != "pool" {
		t.Errorf("card %v", u)
	}
	if got := fmt.Sprint(edges); got != "[[front use] [use use|node]]" {
		t.Errorf("edges %s", got)
	}
	if nodes[2]["parentKey"] != "use" {
		t.Errorf("the entity below hangs from %v", nodes[2]["parentKey"])
	}
}

// The graph that isn't expanded has the entities' own cards and reads no other model.
func TestPlainGraphIsNotFolded(t *testing.T) {
	use := ent("use", "Use", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pool"})
	nodes, _ := graphOf(t, foldWorld(use), "")
	if nodes[1]["folds"] != "" || nodes[1]["shows"] != "" || nodes[1]["title"] != "Use" {
		t.Errorf("card %v", nodes[1])
	}
}

// With the nested model left closed (the entity healthy), the card still shows the nested entity's name and resource.
func TestFoldNestedClosedNestedModelReadsTheNestedEntity(t *testing.T) {
	use := ent("use", "Pool", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pool"})
	w := foldWorld(use)
	w.ents["custom/back"][1].Properties.HealthState = "Healthy"
	nodes, _ := graphOf(t, w, "failing")
	if got := titles(nodes); got != "[front=Front use=Pool]" || nodes[1]["shows"] != "Elastic pool" || nodes[1]["folds"] != "use|pool" || nodes[1]["resourceType"] != "App Service" {
		t.Errorf("cards %s, %v", titles(nodes), nodes[1])
	}
	// the same title: no second line
	use.Properties.DisplayName = "Elastic pool"
	w = foldWorld(use)
	w.ents["custom/back"][1].Properties.HealthState = "Healthy"
	if nodes, _ = graphOf(t, w, "failing"); nodes[1]["shows"] != "" {
		t.Errorf("shows %v for the same title", nodes[1]["shows"])
	}
}

// A nested model is read once for the expansion, the shapes and the faces.
func TestNestedModelsAreReadOnce(t *testing.T) {
	d := viewsOf(foldWorld(ent("use", "Use", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pool"})))
	r := newReads(d)
	ctx := context.Background()
	if a, b := r.get(ctx, "custom/back"), r.get(ctx, "custom/back"); a != b || a.root != "back" || !a.hasChild["pool"] {
		t.Errorf("read %v and %v", a, b)
	}
}

// A chain of pure nesting entities folds to its end, open, closed and half and half.
func TestFoldNestedChain(t *testing.T) {
	nest := func(model, entity string) *healthmodels.Nesting {
		return &healthmodels.Nesting{ModelID: model, Entity: entity}
	}
	use := ent("use", "Use", false, nest("custom/mid", "mid-pool"))
	midPool := ent("mid-pool", "Mid pool", false, nest("custom/back", "pool"))
	nodes, edges := graphOf(t, chainWorld(use, midPool), core.ExpandAll)
	if got := titles(nodes); got != "[front=Front use=Use use|mid-pool|node=Node]" {
		t.Fatalf("open: %s", got)
	}
	if u := nodes[1]; u["shows"] != "Elastic pool" || u["nestedModel"] != "custom/back" || u["nestedEntity"] != "pool" || u["resourceType"] != "App Service" || u["folds"] != "use|mid-pool|pool" {
		t.Errorf("open card %v", u)
	}
	if got := fmt.Sprint(edges); got != "[[front use] [use use|mid-pool|node]]" {
		t.Errorf("open edges %s", got)
	}
	// closed: every entity healthy, so nothing opens
	w := chainWorld(use, midPool)
	w.ents["custom/back"][1].Properties.HealthState = "Healthy"
	nodes, _ = graphOf(t, w, "failing")
	if u := nodes[1]; len(nodes) != 2 || u["shows"] != "Elastic pool" || u["nestedModel"] != "custom/back" || u["resourceType"] != "App Service" || u["folds"] != "use|mid-pool|pool" {
		t.Errorf("closed: %s, %v", titles(nodes), u)
	}
	// a chain ending in a root reference
	midPool = ent("mid-pool", "Mid pool", false, nest("custom/back", ""))
	nodes, _ = graphOf(t, chainWorld(use, midPool), core.ExpandAll)
	if u := nodes[1]; u["shows"] != "Back" || u["nestedModel"] != "custom/back" {
		t.Errorf("chain to a root: %v", u)
	}
}

// A nesting entity of a nested model's root is one card with the root, closed or open: the root's name, the nesting
// entity's id and title, the nested model's children below the card.
func TestFoldNestedRootReference(t *testing.T) {
	use := ent("use", "Use", false, &healthmodels.Nesting{ModelID: "custom/back"})
	w := foldWorld(use)
	w.ents["custom/back"][1].Properties.HealthState = "Healthy"
	nodes, _ := graphOf(t, w, "failing")
	if got := titles(nodes); got != "[front=Front use=Use]" || nodes[1]["shows"] != "Back" || nodes[1]["folds"] != "use" || nodes[1]["nestedModel"] != "custom/back" || nodes[1]["nestedEntity"] != "" {
		t.Errorf("closed: %s, %v", titles(nodes), nodes[1])
	}
	nodes, edges := graphOf(t, foldWorld(use), core.ExpandAll)
	if got := titles(nodes); got != "[front=Front use=Use use|pool=Elastic pool use|node=Node]" || nodes[1]["folds"] != "use" || nodes[1]["shows"] != "Back" {
		t.Errorf("open: %s, %v", titles(nodes), nodes[1])
	}
	if got := fmt.Sprint(edges); got != "[[front use] [use use|pool] [use|pool use|node]]" {
		t.Errorf("edges %s", got)
	}
	// a name that is the root's by name folds too
	use.Properties.Nests.Entity = "back"
	if nodes, _ = graphOf(t, w, "failing"); nodes[1]["shows"] != "Back" || nodes[1]["folds"] != "use" {
		t.Errorf("root by name: %v", nodes[1])
	}
}

// Two entities that nest the same model: the one left closed keeps its Shared mark when it is folded.
func TestFoldNestedKeepsTheSharedMark(t *testing.T) {
	nest := &healthmodels.Nesting{ModelID: "custom/back"}
	w := foldWorld(ent("use", "Use", false, nest))
	w.ents["custom/front"] = append(w.ents["custom/front"], ent("use2", "Use again", false, nest))
	w.rels["custom/front"] = append(w.rels["custom/front"], rel("front", "use2"))
	nodes, _ := graphOf(t, w, core.ExpandAll)
	by := map[any]map[string]any{}
	for _, n := range nodes {
		by[n["id"]] = n
	}
	if by["use"]["sharedWith"] != "" || by["use2"]["sharedWith"] != "use" || by["use2"]["shows"] != "Back" || by["use2"]["folds"] != "use2" || by["use"]["sharedBy"] != "use2" {
		t.Errorf("use %v, use2 %v", by["use"], by["use2"])
	}
}

// An entity with signals of its own, or children, stays as it is.
func TestFoldNestedLeavesOtherNestingEntities(t *testing.T) {
	nest := &healthmodels.Nesting{ModelID: "custom/back", Entity: "pool"}
	own := ent("use", "Use", false, nest)
	own.Properties.SignalGroups.Datasources = &struct {
		Signals []healthmodels.Signal `json:"signals"`
	}{Signals: []healthmodels.Signal{{Name: "errors"}}}
	if nodes, _ := graphOf(t, foldWorld(own), core.ExpandAll); len(nodes) != 4 {
		t.Errorf("own signals: %s", titles(nodes))
	}
	if healthmodels.OnlyNests(own) || !healthmodels.OnlyNests(ent("x", "x", false, nest)) {
		t.Error("OnlyNests")
	}
}
