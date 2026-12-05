package status

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
)

// polledWeb gives a source a key, so a modelStatus query can ask for it alone.
type polledWeb struct {
	web
	key string
}

func (k polledWeb) SourceKey() string { return k.key }

// aside is a second source with one model that nests nothing.
type aside struct{ dstest.Source }

func (aside) SourceKey() string { return "aside" }
func (aside) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: "o/one", Name: "one"}}, nil
}

// A modelStatus query of one source reads that source's models only, and the index it leaves in the cache must still be
// the index of every source: the next modelList reads its references from there.
func TestModelStatusOfOneSourceLeavesTheIndexOfAll(t *testing.T) {
	d := New(&core.Env{
		Sources:    healthmodels.Sources{polledWeb{web{dstest.Source{Prefix: "c/", Model: "x"}}, "polled"}, aside{dstest.Source{Prefix: "o/", Model: "x"}}},
		References: &references.Cache{},
	})
	for _, source := range []string{"aside", "polled", ""} {
		d.References = &references.Cache{}
		q := `{"queryType":"modelStatus"}`
		if source != "" {
			q = `{"queryType":"modelStatus","source":"` + source + `"}`
		}
		dstest.Query(t, d.Handlers(), q)
		f := dstest.Query(t, d.Handlers(), `{"queryType":"modelList"}`).Frames[0]
		found := false
		for i := 0; i < f.Rows(); i++ {
			if column[string](t, f, "value", i) == "c/lib" {
				found = true
				if got := column[int64](t, f, "usedBy", i); got != 2 {
					t.Errorf("after modelStatus of %q: c/lib used by %d, want 2", source, got)
				}
			}
		}
		if !found {
			t.Errorf("no c/lib in the list")
		}
	}
}
