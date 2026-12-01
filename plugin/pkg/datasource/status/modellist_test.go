package status

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// failing is a source that can't list its models.
type failing struct{ dstest.Source }

func (failing) Models(context.Context) ([]healthmodels.Model, error) {
	return nil, errors.New("throttled")
}

// A source that failed is missing from the list; the frame says so, so a reader doesn't take a model's absence for the
// model being gone.
func TestModelListSaysWhenASourceFailed(t *testing.T) {
	list := func(srcs ...healthmodels.Source) (partial any, rows int) {
		t.Helper()
		d := New(&core.Env{Sources: healthmodels.Sources(srcs)})
		r := dstest.Query(t, d.Handlers(), `{"queryType":"modelList"}`)
		if r.Error != nil || len(r.Frames) != 1 {
			t.Fatalf("modelList: %v, %d frames", r.Error, len(r.Frames))
		}
		f := r.Frames[0]
		if f.Meta != nil {
			c, _ := f.Meta.Custom.(map[string]any)
			partial = c["partial"]
		}
		return partial, f.Rows()
	}
	ok := dstest.Source{Prefix: "custom/", Model: "demo"}
	if partial, rows := list(ok); partial != nil || rows != 1 {
		t.Errorf("all sources answered: partial %v, %d rows; want none and 1", partial, rows)
	}
	if partial, rows := list(failing{dstest.Source{Prefix: "/", Model: "shop"}}, ok); partial != true || rows != 1 {
		t.Errorf("one source failed: partial %v, %d rows; want true and 1", partial, rows)
	}
}
