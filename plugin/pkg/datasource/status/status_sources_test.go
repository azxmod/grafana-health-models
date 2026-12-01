package status

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// named is a dstest source with a name and a key of its own, as the real sources have; without a key it has none.
type named struct {
	dstest.Source
	name, key string
}

func (n named) SourceName() string { return n.name }

type keyed struct{ named }

func (k keyed) SourceKey() string { return k.key }

func twoSources() *Views {
	return New(&core.Env{Sources: healthmodels.Sources{
		keyed{named{dstest.Source{Prefix: "/", Model: "shop"}, "Azure Monitor health models", "azure"}},
		keyed{named{dstest.Source{Prefix: "custom/", Model: "demo"}, "Custom health models", "custom"}},
	}})
}

func TestModelSourcesListsKeyAndName(t *testing.T) {
	r := dstest.Query(t, twoSources().Handlers(), `{"queryType":"modelSources"}`)
	if r.Error != nil || len(r.Frames) != 1 {
		t.Fatalf("modelSources: %v, %d frames", r.Error, len(r.Frames))
	}
	f := r.Frames[0]
	if f.Rows() != 2 || dstest.Col(f, "key").At(1) != "custom" || dstest.Col(f, "name").At(0) != "Azure Monitor health models" {
		t.Errorf("modelSources = %v; want both sources, key then name", f)
	}
}

// A source without a key is keyed by its place, so two of them (or one named like another) can't be mixed up.
func TestModelSourcesKeyASourceWithoutOneByItsPlace(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{
		named{dstest.Source{Prefix: "/", Model: "shop"}, "Same name", ""},
		named{dstest.Source{Prefix: "custom/", Model: "demo"}, "Same name", ""},
	}})
	r := dstest.Query(t, d.Handlers(), `{"queryType":"modelSources"}`)
	if r.Error != nil || dstest.Col(r.Frames[0], "key").At(0) != "source-1" || dstest.Col(r.Frames[0], "key").At(1) != "source-2" {
		t.Fatalf("keys = %v, %v; want source-1 and source-2", r.Frames, r.Error)
	}
	r = dstest.Query(t, d.Handlers(), `{"queryType":"modelStatus","source":"source-2"}`)
	if r.Error != nil || r.Frames[0].Rows() != 1 || dstest.Col(r.Frames[0], "Model").At(0) != "demo" {
		t.Errorf("source-2 = %v, %v; want demo only", r.Frames, r.Error)
	}
}

func TestModelStatusReadsOnlyTheSourceAsked(t *testing.T) {
	h := twoSources().Handlers()
	rows := func(json string) (names []any) {
		t.Helper()
		r := dstest.Query(t, h, json)
		if r.Error != nil {
			t.Fatal(r.Error)
		}
		for i := 0; i < r.Frames[0].Rows(); i++ {
			names = append(names, dstest.Col(r.Frames[0], "Model").At(i))
		}
		return names
	}
	if got := rows(`{"queryType":"modelStatus"}`); len(got) != 2 {
		t.Errorf("without a source: %v; want both models", got)
	}
	if got := rows(`{"queryType":"modelStatus","source":"custom"}`); len(got) != 1 || got[0] != "demo" {
		t.Errorf("custom only: %v; want demo", got)
	}
	if got := rows(`{"queryType":"modelStatus","source":"azure"}`); len(got) != 1 || got[0] != "shop" {
		t.Errorf("azure only: %v; want shop", got)
	}
	if r := dstest.Query(t, h, `{"queryType":"modelStatus","source":"nope"}`); r.Error == nil {
		t.Error("an unknown source succeeded")
	}
}
