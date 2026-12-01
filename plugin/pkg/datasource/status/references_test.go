package status

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// web has three models: "front" and "back" both nest "lib" (shared), "front" also nests "back" (nested in 1) and
// "lib" is nested by two.
type web struct{ dstest.Source }

func (web) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: "c/front", Name: "front"}, {ID: "c/back", Name: "back"}, {ID: "c/lib", Name: "lib"}}, nil
}

func (web) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	nest := func(name, model string) healthmodels.Entity {
		var e healthmodels.Entity
		e.Name = name
		e.Properties.Nests = &healthmodels.Nesting{ModelID: model}
		return e
	}
	var root healthmodels.Entity
	root.Name = id[len("c/"):]
	switch id {
	case "c/front":
		return []healthmodels.Entity{root, nest("f-lib", "c/lib"), nest("f-back", "c/back")}, nil
	case "c/back":
		return []healthmodels.Entity{root, nest("b-lib", "c/lib")}, nil
	}
	return []healthmodels.Entity{root}, nil
}

func (web) NestedModel(e healthmodels.Entity) (string, string) {
	if n := e.Properties.Nests; n != nil {
		return n.ModelID, n.Entity
	}
	return "", ""
}

func column[T any](t *testing.T, f *data.Frame, name string, i int) T {
	t.Helper()
	x, _ := f.FieldByName(name)
	if x == nil {
		t.Fatalf("no column %s", name)
	}
	return x.At(i).(T)
}

// modelList and modelStatus say how many models use a model and whether it is a main one.
func TestModelListAndStatusSayUsedByAndMain(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{web{dstest.Source{Prefix: "c/", Model: "x"}}}})
	r := dstest.Query(t, d.Handlers(), `{"queryType":"modelList"}`)
	f := r.Frames[0]
	want := map[string]struct {
		used int64
		main bool
	}{"c/front": {0, true}, "c/back": {1, false}, "c/lib": {2, false}}
	for i := 0; i < f.Rows(); i++ {
		id := column[string](t, f, "value", i)
		if got := (struct {
			used int64
			main bool
		}{column[int64](t, f, "usedBy", i), column[bool](t, f, "main", i)}); got != want[id] {
			t.Errorf("modelList %s: %+v, want %+v", id, got, want[id])
		}
	}
	if c, _ := f.Meta.Custom.(map[string]any); c["referencesComplete"] != true {
		t.Errorf("meta %v", f.Meta.Custom)
	}

	r = dstest.Query(t, d.Handlers(), `{"queryType":"modelStatus"}`)
	s := r.Frames[0]
	for i := 0; i < s.Rows(); i++ {
		id := column[string](t, s, "id", i)
		if got := column[int64](t, s, "Nested in", i); got != want[id].used {
			t.Errorf("modelStatus %s nested in %d, want %d", id, got, want[id].used)
		}
		if got := column[bool](t, s, "Main", i); got != want[id].main {
			t.Errorf("modelStatus %s main %v", id, got)
		}
		if id == "c/lib" {
			var used []struct {
				Model, Name string
				Entities    []string
			}
			if err := json.Unmarshal([]byte(column[string](t, s, "Nested in names", i)), &used); err != nil || len(used) != 2 || used[0].Name == "" {
				t.Errorf("lib's referrers: %v %+v", err, used)
			}
		}
	}
}

// The model list has the main models by name, then the nested ones, labeled with where they are nested; the default
// model comes first.
func TestModelListOrderAndLabels(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{web{dstest.Source{Prefix: "c/", Model: "x"}}}})
	list := func(q string) (ids, labels []string) {
		f := dstest.Query(t, d.Handlers(), q).Frames[0]
		for i := 0; i < f.Rows(); i++ {
			ids, labels = append(ids, column[string](t, f, "value", i)), append(labels, column[string](t, f, "text", i))
		}
		return
	}
	ids, labels := list(`{"queryType":"modelList"}`)
	if !slices.Equal(ids, []string{"c/front", "c/back", "c/lib"}) ||
		!slices.Equal(labels, []string{"front", "back \u00b7 in front", "lib \u00b7 in 2 models"}) {
		t.Errorf("order and labels: %v %v", ids, labels)
	}
	// The model's own name has a column of its own: the label is for people, names are matched against name
	f := dstest.Query(t, d.Handlers(), `{"queryType":"modelList"}`).Frames[0]
	var names []string
	for i := 0; i < f.Rows(); i++ {
		names = append(names, column[string](t, f, "name", i))
	}
	if !slices.Equal(names, []string{"front", "back", "lib"}) {
		t.Errorf("names: %v", names)
	}
	if ids, _ := list(`{"queryType":"modelList","defaultModel":"c/lib"}`); ids[0] != "c/lib" || len(ids) != 3 {
		t.Errorf("the default first: %v", ids)
	}
}
