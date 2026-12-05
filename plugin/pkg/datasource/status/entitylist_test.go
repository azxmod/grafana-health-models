package status

import (
	"context"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// graphSource is dstest's model with a root and two entities of the same name under different parents.
type graphSource struct{ dstest.Source }

func (graphSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	var out []healthmodels.Entity
	for _, n := range []string{"shop", "web", "api", "db-web", "db-api"} {
		e := healthmodels.Entity{Name: n}
		e.Properties.DisplayName = map[string]string{"db-web": "Database", "db-api": "Database"}[n]
		out = append(out, e)
	}
	return out, nil
}

func (graphSource) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	rel := func(p, c string) (r healthmodels.Relationship) {
		r.Properties.ParentEntityName, r.Properties.ChildEntityName = p, c
		return r
	}
	return []healthmodels.Relationship{rel("shop", "web"), rel("shop", "api"), rel("web", "db-web"), rel("api", "db-api")}, nil
}

// The entity list has, beside text and value, the icon, the parent's title and whether the entity is the root.
func TestEntityListTellsRootAndParent(t *testing.T) {
	v := New(&core.Env{Sources: healthmodels.Sources{graphSource{dstest.Source{Prefix: "x/", Model: "shop"}}}})
	frames, err := v.entityList(context.Background(), core.Query{ModelID: "x/shop"}, backend.DataQuery{})
	if err != nil || len(frames) != 1 {
		t.Fatalf("frames %v, err %v", frames, err)
	}
	f := frames[0]
	col := func(name string) *int {
		for i, fl := range f.Fields {
			if fl.Name == name {
				return &i
			}
		}
		t.Fatalf("no %s column", name)
		return nil
	}
	text, value, parent, root, icon := *col("text"), *col("value"), *col("parent"), *col("root"), *col("icon")
	if f.Rows() != 5 || f.Fields[icon].Len() != 5 {
		t.Fatalf("%d rows", f.Rows())
	}
	for i := 0; i < f.Rows(); i++ {
		name := f.Fields[value].At(i).(string)
		wantRoot := name == "shop"
		if f.Fields[root].At(i).(bool) != wantRoot {
			t.Errorf("%s root = %v", name, !wantRoot)
		}
		if name == "db-api" && (f.Fields[text].At(i) != "Database" || f.Fields[parent].At(i) != "api") {
			t.Errorf("db-api: %v under %v", f.Fields[text].At(i), f.Fields[parent].At(i))
		}
		if name == "db-web" && f.Fields[parent].At(i) != "web" {
			t.Errorf("db-web under %v", f.Fields[parent].At(i))
		}
	}
}
