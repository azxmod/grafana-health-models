package graph

import (
	"context"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// shops is a source of two models: "front" has an entity that nests "back".
type shops struct{ dstest.Source }

func (shops) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: "custom/front", Name: "front"}, {ID: "custom/back", Name: "back"}}, nil
}

func (shops) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	if id != "custom/front" {
		return []healthmodels.Entity{{Name: "back"}}, nil
	}
	var nesting healthmodels.Entity
	nesting.Name = "checkout"
	nesting.Properties.DisplayName = "Checkout"
	nesting.Properties.HealthState = "Degraded"
	nesting.Properties.Nests = &healthmodels.Nesting{ModelID: "custom/back", Entity: "pay"}
	var root healthmodels.Entity
	root.Name = "front"
	root.Properties.DisplayName = "Front shop"
	return []healthmodels.Entity{root, nesting}, nil
}

func (shops) NestedModel(e healthmodels.Entity) (string, string) {
	if n := e.Properties.Nests; n != nil {
		return n.ModelID, n.Entity
	}
	return "", ""
}

// The models that nest a model come back with the nesting entity, its state, the parent model's name and the
// entity of the asked model it references; a model nobody nests has none.
func TestParentsOf(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{shops{dstest.Source{Prefix: "custom/", Model: "x"}}}})
	rows := d.parentsOf(context.Background(), "custom/back")
	want := parent{model: "custom/front", modelName: "front", entity: "checkout", title: "Checkout", state: "Degraded", nestedEntity: "pay"}
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("parents of back = %+v, want [%+v]", rows, want)
	}
	if rows := d.parentsOf(context.Background(), "custom/front"); len(rows) != 0 {
		t.Errorf("nobody nests front: %+v", rows)
	}
}

func frameField(f *data.Frame, name string, i int) any {
	x, _ := f.FieldByName(name)
	return x.At(i)
}

// The graph query with Parents gets a card of kind parent for each, titled as the entity is and keyed by the model
// above, and an edge to the entity it references or to the root.
func TestAppendParents(t *testing.T) {
	var root, pay healthmodels.Entity
	root.Name, pay.Name = "back", "pay"
	rels := []healthmodels.Relationship{{Name: "r"}}
	rels[0].Properties.ParentEntityName, rels[0].Properties.ChildEntityName = "back", "pay"
	entities := []healthmodels.Entity{root, pay}
	frames := graphFrames("back", entities, rels, nil, nil, nil)
	rows := []parent{
		{"custom/front", "front", "checkout", "Checkout", "Degraded", "pay", false},
		{"custom/front", "front", "a|b", "A and B", "Healthy", "", false},
	}
	appendParents(frames, rows, entities, rels)
	nodes, edges := frames[0], frames[1]
	if nodes.Rows() != 4 || edges.Rows() != 3 {
		t.Fatalf("%d cards and %d edges, want 4 and 3", nodes.Rows(), edges.Rows())
	}
	if frameField(nodes, "id", 2) != "~up|custom/front|checkout" || frameField(nodes, "kind", 2) != KindParent ||
		frameField(nodes, "parentKey", 2) != "~up|custom/front" || frameField(nodes, "name", 2) != "checkout" || frameField(nodes, "model", 2) != "front" {
		t.Errorf("card 2 = %v %v %v %v", frameField(nodes, "id", 2), frameField(nodes, "kind", 2), frameField(nodes, "parentKey", 2), frameField(nodes, "name", 2))
	}
	// the name keeps its bar, and each edge goes to the entity it references or to the root
	if frameField(nodes, "name", 3) != "a|b" || frameField(edges, "target", 1) != "pay" || frameField(edges, "target", 2) != "back" {
		t.Errorf("name %v, edge targets %v %v", frameField(nodes, "name", 3), frameField(edges, "target", 1), frameField(edges, "target", 2))
	}
}

// A model with no root (every entity is somebody's child) draws no parents.
func TestAppendParentsNeedsARoot(t *testing.T) {
	var a, b healthmodels.Entity
	a.Name, b.Name = "a", "b"
	rels := []healthmodels.Relationship{{}, {}}
	rels[0].Properties.ParentEntityName, rels[0].Properties.ChildEntityName = "a", "b"
	rels[1].Properties.ParentEntityName, rels[1].Properties.ChildEntityName = "b", "a"
	entities := []healthmodels.Entity{a, b}
	frames := graphFrames("m", entities, rels, nil, nil, nil)
	appendParents(frames, []parent{{"custom/front", "front", "x", "X", "Healthy", "", false}}, entities, rels)
	if frames[0].Rows() != 2 {
		t.Errorf("%d cards, want 2", frames[0].Rows())
	}
}

// The dependents of an entity are the entities of other models that nest it, an entity above it or the model; one
// that nests another entity of the model doesn't depend on it, and a commitment has none.
func TestDependentsOf(t *testing.T) {
	var root, pay, other healthmodels.Entity
	root.Name, pay.Name, other.Name = "back", "pay", "other"
	rels := []healthmodels.Relationship{{}, {}}
	rels[0].Properties.ParentEntityName, rels[0].Properties.ChildEntityName = "back", "pay"
	rels[1].Properties.ParentEntityName, rels[1].Properties.ChildEntityName = "back", "other"
	entities := []healthmodels.Entity{root, pay, other}
	d := New(&core.Env{Sources: healthmodels.Sources{shops{dstest.Source{Prefix: "custom/", Model: "x"}}}})
	ctx := context.Background()
	if rows := d.dependentsOf(ctx, "custom/back", "pay", entities, rels); len(rows) != 1 || rows[0].entity != "front" {
		t.Errorf("dependents of pay = %+v, want the root of front", rows)
	}
	if rows := d.dependentsOf(ctx, "custom/back", "other", entities, rels); len(rows) != 0 {
		t.Errorf("checkout nests pay, not other: %+v", rows)
	}
	if rows := d.dependentsOf(ctx, "custom/back", "back", entities, rels); len(rows) != 0 {
		t.Errorf("checkout nests pay, not the root: %+v", rows)
	}
	objective := 99.0
	entities[1].Properties.HealthObjective = &objective
	if rows := d.dependentsOf(ctx, "custom/back", "pay", entities, rels); len(rows) != 0 {
		t.Errorf("a commitment has no dependents: %+v", rows)
	}
}

// tiers is "front" with a root, a commitment (Sales) and an entity that nests "back"'s pay under the commitment; the
// entity is named for what it nests unless named says otherwise.
type tiers struct {
	shops
	nesting string
	withObj bool
}

func (t tiers) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	if id != "custom/front" {
		return t.shops.Entities(context.Background(), id)
	}
	var root, sales, nest healthmodels.Entity
	root.Name = "front"
	sales.Name, sales.Properties.DisplayName = "sales", "Sales"
	if t.withObj {
		o := 99.0
		sales.Properties.HealthObjective = &o
	}
	nest.Name, nest.Properties.DisplayName = "checkout", t.nesting
	nest.Properties.Nests = &healthmodels.Nesting{ModelID: "custom/back", Entity: "pay"}
	return []healthmodels.Entity{root, sales, nest}, nil
}

func (t tiers) Relationships(_ context.Context, id string) ([]healthmodels.Relationship, error) {
	if id != "custom/front" {
		return nil, nil
	}
	rels := []healthmodels.Relationship{{}, {}}
	rels[0].Properties.ParentEntityName, rels[0].Properties.ChildEntityName = "front", "sales"
	rels[1].Properties.ParentEntityName, rels[1].Properties.ChildEntityName = "sales", "checkout"
	return rels, nil
}

// The dependents are who is affected: the commitments above the nesting entity, not the entity that only nests; with no
// commitment the root when the nesting entity repeats the name of what it nests, else the entity.
func TestDependentsAreWhoIsAffected(t *testing.T) {
	var root, pay healthmodels.Entity
	root.Name, pay.Name, pay.Properties.DisplayName = "back", "pay", "Pay"
	rels := []healthmodels.Relationship{{}}
	rels[0].Properties.ParentEntityName, rels[0].Properties.ChildEntityName = "back", "pay"
	entities := []healthmodels.Entity{root, pay}
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		src     tiers
		want    string
		commits bool
	}{
		{"a commitment above", tiers{nesting: "Pay", withObj: true}, "sales", true},
		{"no commitment, the root", tiers{nesting: "Card processing"}, "front", false},
	} {
		tc.src.shops = shops{dstest.Source{Prefix: "custom/", Model: "x"}}
		d := New(&core.Env{Sources: healthmodels.Sources{tc.src}})
		rows := d.dependentsOf(ctx, "custom/back", "pay", entities, rels)
		if len(rows) != 1 || rows[0].entity != tc.want || rows[0].commitment != tc.commits {
			t.Errorf("%s: %+v, want %s", tc.name, rows, tc.want)
		}
	}
}

// polledShops is a polled source (like Azure) whose "front" model the poll has not read yet: it counts the reads.
type polledShops struct {
	shops
	read *int
	has  map[string]bool
}

func (p polledShops) Entities(ctx context.Context, id string) ([]healthmodels.Entity, error) {
	*p.read++
	return p.shops.Entities(ctx, id)
}
func (polledShops) PollModels(context.Context) ([]healthmodels.Model, error) { return nil, nil }
func (polledShops) PollModel(context.Context, string) (healthmodels.ModelSnapshot, error) {
	return healthmodels.ModelSnapshot{}, nil
}
func (p polledShops) ReadAt(_ context.Context, id string) (time.Time, bool) {
	return time.Now(), p.has[id]
}

// A model of a polled source that the poll has no snapshot of is not read (no live read from this query), .
func TestParentsNeverReadAModelWithoutSnapshot(t *testing.T) {
	reads := 0
	ctx := context.Background()
	src := polledShops{shops: shops{dstest.Source{Prefix: "custom/", Model: "x"}}, read: &reads, has: map[string]bool{}}
	d := New(&core.Env{Sources: healthmodels.Sources{src}})
	if rows := d.parentsOf(ctx, "custom/back"); len(rows) != 0 || reads != 0 {
		t.Fatalf("no snapshot: %d rows, %d reads; want none", len(rows), reads)
	}
	// Once the poll has read it, it is a parent
	src.has["custom/front"] = true
	if rows := d.parentsOf(ctx, "custom/back"); len(rows) != 1 || reads == 0 {
		t.Errorf("with a snapshot: %d rows, %d reads, want 1 row", len(rows), reads)
	}
}
