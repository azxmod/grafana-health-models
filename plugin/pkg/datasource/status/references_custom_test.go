package status

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// otherSource stands for the Azure source: its key is "azure", it owns the IDs under /m/ and lists the models named.
type otherSource struct {
	healthmodels.Source
	key    string
	models []string
}

func (o otherSource) SourceKey() string          { return o.key }
func (o otherSource) Owns(id string) bool        { return strings.HasPrefix(id, "/m/") }
func (o otherSource) ModelName(id string) string { return strings.TrimPrefix(id, "/m/") }
func (o otherSource) Models(context.Context) ([]healthmodels.Model, error) {
	var out []healthmodels.Model
	for _, n := range o.models {
		// "group/name": two models can share a name in different groups
		out = append(out, healthmodels.Model{ID: "/m/" + n, Name: n[strings.LastIndex(n, "/")+1:]})
	}
	return out, nil
}

func customDir(t *testing.T, nests string) string {
	t.Helper()
	dir := t.TempDir()
	file := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: front\nentities:\n  - name: front\n  - name: ext\n    nests: { " +
		nests + " }\nrelationships:\n  - { parent: front, child: ext }\n"
	if err := os.WriteFile(filepath.Join(dir, "front.yaml"), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func index(t *testing.T, nests string, azure otherSource) *references.Index {
	t.Helper()
	srcs := healthmodels.Sources{custom.New(customDir(t, nests)), azure}
	return references.Build(context.Background(), srcs)
}

// A custom entity that nests a model of another source by its name (the ID is the evaluator's find, absent in the file)
// is a reference to the one model of that source with the name: the model is nested in 1 and is not main; the custom model
// is main.
func TestIndexResolvesAnExternalNestByName(t *testing.T) {
	x := index(t, "source: azure, model: Example-Shop", otherSource{key: "azure", models: []string{"example-shop", "other"}})
	if !x.Complete() {
		t.Fatal("complete")
	}
	if x.Count("/m/example-shop") != 1 || x.Main("/m/example-shop") || !x.Main("custom/front") || !x.Main("/m/other") {
		t.Errorf("by name: example-shop nested in %d, %v", x.Count("/m/example-shop"), x.Referrers("/m/example-shop"))
	}
	if r := x.Referrers("/m/example-shop"); len(r) != 1 || r[0].Model != "custom/front" || r[0].Entities[0] != "ext" || r[0].Name != "front" {
		t.Errorf("referrers = %+v", r)
	}
	// By ID
	y := index(t, "source: azure, modelId: /m/example-shop", otherSource{key: "azure", models: []string{"example-shop"}})
	if y.Count("/m/example-shop") != 1 {
		t.Errorf("by ID: nested in %d", y.Count("/m/example-shop"))
	}
}

// A name no model of the source has, a source that isn't there and a name two models share are no reference, and the
// index stays complete (nothing listed is unread).
func TestIndexLeavesOutWhatTheNameDoesNotFind(t *testing.T) {
	for name, c := range map[string]struct {
		nests string
		azure otherSource
	}{
		"missing":   {"source: azure, model: gone", otherSource{key: "azure", models: []string{"example-shop"}}},
		"no source": {"source: elsewhere, model: example-shop", otherSource{key: "azure", models: []string{"example-shop"}}},
		"ambiguous": {"source: azure, model: example-shop", otherSource{key: "azure", models: []string{"a/example-shop", "b/EXAMPLE-SHOP"}}},
		"failed":    {"source: azure, model: example-shop", otherSource{key: "azure"}},
	} {
		x := index(t, c.nests, c.azure)
		if !x.Complete() || !x.Main("custom/front") {
			t.Errorf("%s: complete %v", name, x.Complete())
		}
		for _, m := range c.azure.models {
			if x.Count("/m/"+m) != 0 {
				t.Errorf("%s: %s nested in %d, want none", name, m, x.Count("/m/"+m))
			}
		}
	}
}

// parents of the nested model: the graph's row above it holds the custom entity that nests it by name.
func TestParentsOfAnExternalNestByName(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{custom.New(customDir(t, "source: azure, model: example-shop")), otherSource{key: "azure", models: []string{"example-shop"}}}})
	if refs := d.RefIndex(context.Background()).UsedBy("/m/example-shop"); len(refs) != 1 || refs[0].Model != "custom/front" {
		t.Errorf("refs = %+v", refs)
	}
}
