package status

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
)

// counting counts how often the models are listed.
type counting struct {
	web
	lists *int
}

func (c counting) Models(ctx context.Context) ([]healthmodels.Model, error) {
	*c.lists++
	return c.web.Models(ctx)
}

// A query lists the models once: modelList and modelStatus give the index the listing they made, and a cached index
// lists nothing.
func TestAQueryListsTheModelsOnce(t *testing.T) {
	var lists int
	env := &core.Env{Sources: healthmodels.Sources{counting{web{dstest.Source{Prefix: "c/", Model: "x"}}, &lists}}, References: &references.Cache{}}
	d := New(env)
	for i, q := range []string{`{"queryType":"modelList"}`, `{"queryType":"modelList"}`, `{"queryType":"modelStatus"}`} {
		before := lists
		if r := dstest.Query(t, d.Handlers(), q); r.Error != nil {
			t.Fatal(r.Error)
		}
		if lists-before != 1 {
			t.Errorf("query %d (%s) listed the models %d times, want 1", i, q, lists-before)
		}
	}
}
