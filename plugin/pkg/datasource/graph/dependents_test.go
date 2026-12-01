package graph

import (
	"context"
	"fmt"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
	notifygraph "github.com/azxmod/grafana-health-models/pkg/engine/notify/graph"
)

// world is a source of models given by their entities and relationships.
type world struct {
	dstest.Source
	models []healthmodels.Model
	ents   map[string][]healthmodels.Entity
	rels   map[string][]healthmodels.Relationship
}

func (w world) Models(context.Context) ([]healthmodels.Model, error) { return w.models, nil }
func (w world) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	return w.ents[id], nil
}
func (w world) Relationships(_ context.Context, id string) ([]healthmodels.Relationship, error) {
	return w.rels[id], nil
}
func (world) NestedModel(e healthmodels.Entity) (string, string) {
	if n := e.Properties.Nests; n != nil {
		return n.ModelID, n.Entity
	}
	return "", ""
}

func ent(name, title string, commitment bool, nests *healthmodels.Nesting) healthmodels.Entity {
	var e healthmodels.Entity
	e.Name = name
	e.Properties.DisplayName = title
	e.Properties.Nests = nests
	if commitment {
		o := 99.0
		e.Properties.HealthObjective = &o
	}
	return e
}

func rel(parent, child string) healthmodels.Relationship {
	var r healthmodels.Relationship
	r.Properties.ParentEntityName, r.Properties.ChildEntityName = parent, child
	return r
}

func viewsOf(w world) *Views {
	return New(&core.Env{Sources: healthmodels.Sources{w}})
}

func entityNames(rows []parent) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.model + "/" + r.entity + ">" + r.nestedEntity
	}
	return out
}

// back is nested by front's entities; its root is "back", with pay and other below.
func backModel() ([]healthmodels.Entity, []healthmodels.Relationship) {
	return []healthmodels.Entity{ent("back", "Back", false, nil), ent("pay", "Pay", false, nil), ent("other", "Other", false, nil)},
		[]healthmodels.Relationship{rel("back", "pay"), rel("back", "other")}
}

// Only the models of the alerted model's tenant are listed: the image goes to a chat channel.
func TestDependentsOnlyOfTheSameTenant(t *testing.T) {
	be, br := backModel()
	nest := &healthmodels.Nesting{ModelID: "custom/back", Entity: "pay"}
	w := world{
		Source: dstest.Source{Prefix: "custom/", Model: "x"},
		models: []healthmodels.Model{{ID: "custom/back", Name: "back"}, {ID: "custom/front", Name: "front"}, {ID: "custom/foreign", Name: "foreign", Tenant: "t2"}, {ID: "custom/other", Name: "other", Tenant: "default"}},
		ents: map[string][]healthmodels.Entity{"custom/back": be,
			"custom/front":   {ent("front", "Front", false, nil), ent("use", "Use", false, nest)},
			"custom/foreign": {ent("foreign", "Foreign", false, nil), ent("use", "Use", false, nest)},
			"custom/other":   {ent("other", "Other models", false, nil), ent("use", "Use", false, nest)}},
		rels: map[string][]healthmodels.Relationship{"custom/front": {rel("front", "use")}, "custom/foreign": {rel("foreign", "use")}, "custom/other": {rel("other", "use")}},
	}
	rows := viewsOf(w).dependentsOf(context.Background(), "custom/back", "pay", be, br)
	got := entityNames(rows)
	if len(got) != 2 || got[0] != "custom/front/front>pay" || got[1] != "custom/other/other>pay" {
		t.Errorf("rows %v, want the models of the Default tenant only", got)
	}
	// the alerted model in the other tenant sees the other's
	w.models[0].Tenant = "t2"
	got = entityNames(viewsOf(w).dependentsOf(context.Background(), "custom/back", "pay", be, br))
	if len(got) != 1 || got[0] != "custom/foreign/foreign>pay" {
		t.Errorf("rows %v, want the t2 model only", got)
	}
	// a model that isn't listed has no tenant, so nothing
	w.models = w.models[1:]
	if got := viewsOf(w).dependentsOf(context.Background(), "custom/back", "pay", be, br); len(got) != 0 {
		t.Errorf("rows %v for a model that isn't listed", got)
	}
}

// The root of the model has no dependents in its image, as a commitment has none.
func TestDependentsNoneForTheRoot(t *testing.T) {
	be, br := backModel()
	w := world{Source: dstest.Source{Prefix: "custom/", Model: "x"},
		models: []healthmodels.Model{{ID: "custom/back"}, {ID: "custom/front"}},
		ents: map[string][]healthmodels.Entity{"custom/back": be,
			"custom/front": {ent("front", "Front", false, nil), ent("use", "Use", false, &healthmodels.Nesting{ModelID: "custom/back"})}},
		rels: map[string][]healthmodels.Relationship{"custom/front": {rel("front", "use")}}}
	d := viewsOf(w)
	if rows := d.dependentsOf(context.Background(), "custom/back", "pay", be, br); len(rows) != 1 {
		t.Fatalf("pay: %v, want the front model (its use nests the root)", entityNames(rows))
	}
	if rows := d.dependentsOf(context.Background(), "custom/back", "back", be, br); len(rows) != 0 {
		t.Errorf("the root: %v, want none", entityNames(rows))
	}
}

// Every commitment is returned, past any card cap, so a row folds with its count right.
func TestDependentsAreNotCapped(t *testing.T) {
	be, br := backModel()
	front := []healthmodels.Entity{ent("front", "Front", false, nil), ent("use", "Use", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pay"})}
	rels := []healthmodels.Relationship{}
	for i := 0; i < 150; i++ {
		name := fmt.Sprintf("c%03d", i)
		front = append(front, ent(name, name, true, nil))
		rels = append(rels, rel("front", name), rel(name, "use"))
	}
	w := world{Source: dstest.Source{Prefix: "custom/", Model: "x"},
		models: []healthmodels.Model{{ID: "custom/back"}, {ID: "custom/front"}},
		ents:   map[string][]healthmodels.Entity{"custom/back": be, "custom/front": front},
		rels:   map[string][]healthmodels.Relationship{"custom/front": rels}}
	rows := viewsOf(w).dependentsOf(context.Background(), "custom/back", "pay", be, br)
	if len(rows) != 150 {
		t.Errorf("%d cards, want 150", len(rows))
	}
}

// Several nesting entities of one model: each nests its own entity, and one that nests an entity that isn't above the
// alerted one is left out.
func TestDependentsOfSeveralNestingEntitiesInOneModel(t *testing.T) {
	be, br := backModel()
	front := []healthmodels.Entity{ent("front", "Front", false, nil),
		ent("sales", "Sales", true, nil), ent("pay-use", "Pay", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pay"}),
		ent("root-use", "Back", false, &healthmodels.Nesting{ModelID: "custom/back"}),
		ent("other-use", "Other", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "other"})}
	w := world{Source: dstest.Source{Prefix: "custom/", Model: "x"},
		models: []healthmodels.Model{{ID: "custom/back"}, {ID: "custom/front"}},
		ents:   map[string][]healthmodels.Entity{"custom/back": be, "custom/front": front},
		rels: map[string][]healthmodels.Relationship{"custom/front": {rel("front", "sales"), rel("sales", "pay-use"),
			rel("front", "root-use"), rel("front", "other-use")}}}
	got := entityNames(viewsOf(w).dependentsOf(context.Background(), "custom/back", "pay", be, br))
	want := []string{"custom/front/sales>pay", "custom/front/front>"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("rows %v, want %v", got, want)
	}
}

// A card that hangs from the same entity twice has one edge; one that hangs from two entities has an edge to each.
func TestAppendParentsDedupesEdges(t *testing.T) {
	be, br := backModel()
	frames := graphFrames("back", be, br, nil, nil, nil)
	rows := []parent{
		{"custom/front", "front", "sales", "Sales", "Healthy", "pay", true},
		{"custom/front", "front", "sales", "Sales", "Healthy", "pay", true},
		{"custom/front", "front", "sales", "Sales", "Healthy", "other", true},
	}
	appendParents(frames, rows, be, br)
	nodes, edges := frames[0], frames[1]
	if nodes.Rows() != 4 || edges.Rows() != 4 {
		t.Fatalf("%d cards and %d edges, want 4 and 4", nodes.Rows(), edges.Rows())
	}
	seen := map[any]bool{}
	for i := len(br); i < edges.Rows(); i++ {
		if id := frameField(edges, "id", i); seen[id] {
			t.Errorf("edge id %v twice", id)
		} else {
			seen[id] = true
		}
	}
}

// The app's image (notify/graph) names the cards of the models above and the kinds the way this view and the layout do.
func TestImageConstantsMatchTheViewAndTheLayout(t *testing.T) {
	if notifygraph.ParentPrefix != ParentPrefix {
		t.Errorf("ParentPrefix %q here, %q in notify/graph", ParentPrefix, notifygraph.ParentPrefix)
	}
	for _, c := range [][2]string{{notifygraph.KindOwn, KindOwn}, {notifygraph.KindNested, KindNested}, {notifygraph.KindParent, KindParent},
		{notifygraph.KindOwn, graphlayout.KindOwn}, {notifygraph.KindNested, graphlayout.KindNested}, {notifygraph.KindParent, graphlayout.KindParent}} {
		if c[0] != c[1] {
			t.Errorf("kind %q in notify/graph, %q elsewhere", c[0], c[1])
		}
	}
}
