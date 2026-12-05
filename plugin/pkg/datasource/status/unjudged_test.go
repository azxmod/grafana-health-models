package status

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// empty is a source that answers without a model (what Resource Graph does when the identity lost Reader).
type empty struct{ dstest.Source }

func (empty) Models(context.Context) ([]healthmodels.Model, error) { return nil, nil }

// leftOut is a source that lists a model and has a definition it could not load.
type leftOut struct{ dstest.Source }

func (leftOut) InvalidDefinitions(context.Context) []healthmodels.InvalidDefinition {
	return []healthmodels.InvalidDefinition{{Name: "bad.yaml", Errors: []string{"x"}}}
}

// The models asked about (check) come back as unjudged when their own source did not list completely, so a reader
// does not take their absence for the models being gone.
func TestModelListSaysWhichModelsItCannotJudge(t *testing.T) {
	unjudged := func(srcs ...healthmodels.Source) []string {
		t.Helper()
		d := New(&core.Env{Sources: healthmodels.Sources(srcs)})
		q, _ := json.Marshal(map[string]any{"queryType": "modelList", "check": []string{"/azure/one", "custom/one"}})
		r := dstest.Query(t, d.Handlers(), string(q))
		if r.Error != nil || len(r.Frames) != 1 {
			t.Fatalf("modelList: %v, %d frames", r.Error, len(r.Frames))
		}
		if r.Frames[0].Meta == nil {
			return nil
		}
		c, _ := r.Frames[0].Meta.Custom.(map[string]any)
		var out []string
		switch l := c["unjudged"].(type) {
		case []string:
			out = l
		case []any:
			for _, v := range l {
				out = append(out, v.(string))
			}
		}
		return out
	}
	azure, custom := dstest.Source{Prefix: "/", Model: "shop"}, dstest.Source{Prefix: "custom/", Model: "demo"}
	if got := unjudged(azure, custom); len(got) != 0 {
		t.Errorf("both listed: unjudged %v, want none", got)
	}
	if got := unjudged(empty{azure}, custom); !slices.Equal(got, []string{"/azure/one"}) {
		t.Errorf("Azure answered empty: unjudged %v, want only its model", got)
	}
	if got := unjudged(azure, leftOut{custom}); !slices.Equal(got, []string{"custom/one"}) {
		t.Errorf("a custom definition left out: unjudged %v, want only the custom model", got)
	}
}
