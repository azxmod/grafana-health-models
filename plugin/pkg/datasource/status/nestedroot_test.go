package status

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// rooted is a source with two models, example-shop and a twin of it, whose roots are Degraded; the twin's can't be read.
type rooted struct{ dstest.Source }

func (rooted) SourceKey() string  { return "azure" }
func (rooted) SourceType() string { return "Azure Monitor" }
func (r rooted) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: r.Prefix + "a/example-shop", Name: "example-shop"}, {ID: r.Prefix + "b/example-shop", Name: "example-shop"}, {ID: r.Prefix + "a/other", Name: "other"}}, nil
}
func (r rooted) Entity(_ context.Context, id, name string) (*healthmodels.Entity, error) {
	if id == r.Prefix+"b/example-shop" {
		return nil, errors.New("403 Forbidden")
	}
	e := &healthmodels.Entity{Name: name}
	e.Properties.HealthState = "Degraded"
	return e, nil
}

func TestNestedRootReadsTheMatchingRootsOnly(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{rooted{dstest.Source{Prefix: "/az/", Model: "x"}}}})
	rows := func(q string) [][]any {
		t.Helper()
		r := dstest.Query(t, d.Handlers(), q)
		if r.Error != nil || len(r.Frames) != 1 {
			t.Fatalf("%s: %v, %d frames", q, r.Error, len(r.Frames))
		}
		var out [][]any
		for i := 0; i < r.Frames[0].Rows(); i++ {
			out = append(out, r.Frames[0].RowCopy(i))
		}
		return out
	}
	got := rows(`{"queryType":"nestedRoot","source":"azure","modelName":"EXAMPLE-SHOP"}`)
	if len(got) != 2 || got[0][1] != "/az/a/example-shop" || got[0][2] != "Azure Monitor" || got[0][3] != "Degraded" || got[0][4] != "" ||
		got[1][3] != "" || got[1][4] != "403 Forbidden" {
		t.Errorf("by name = %v", got)
	}
	if got := rows(`{"queryType":"nestedRoot","source":"azure","modelId":"/az/B/example-shop"}`); len(got) != 1 || got[0][1] != "/az/b/example-shop" {
		t.Errorf("by ID = %v", got)
	}
	if got := rows(`{"queryType":"nestedRoot","source":"azure","modelName":"nowhere"}`); len(got) != 0 {
		t.Errorf("missing = %v", got)
	}
	for _, q := range []string{`{"queryType":"nestedRoot","source":"gcp","modelName":"x"}`, `{"queryType":"nestedRoot","source":"azure"}`} {
		if r := dstest.Query(t, d.Handlers(), q); r.Error == nil {
			t.Errorf("%s: no error", q)
		}
	}
}
