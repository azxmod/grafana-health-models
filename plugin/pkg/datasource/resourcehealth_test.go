package datasource

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// rhSource is a source with Resource Health that covers only the entity "web" and refuses "gateway" when asked.
type rhSource struct {
	dstest.Source
	calls *int
}

func (s rhSource) Entity(_ context.Context, _, name string) (*healthmodels.Entity, error) {
	e := &healthmodels.Entity{}
	if err := json.Unmarshal([]byte(`{"name":"`+name+`","properties":{"signalGroups":{"azureResource":{"azureResourceId":"/r/`+name+`"}}}}`), e); err != nil {
		return nil, err
	}
	return e, nil
}

func (s rhSource) ResourceHealthCovers(e healthmodels.Entity) bool { return e.Name != "nested" }

func (s rhSource) ResourceHealthEvents(context.Context, string, time.Time, time.Time) ([]healthmodels.ResourceHealthEvent, error) {
	*s.calls++
	return nil, healthmodels.ErrResourceHealthUnsupported
}

func TestResourceHealthUnsupportedIsAFlaggedEmptyFrame(t *testing.T) {
	calls := 0
	d := ds(core.Env{Sources: healthmodels.Sources{rhSource{dstest.Source{Prefix: "/", Model: "shop"}, &calls}}})

	r := query(t, d, `{"queryType":"resourceHealthEvents","modelId":"/shop","entity":"gateway"}`)
	if r.Error != nil {
		t.Fatalf("an unsupported type is not an error: %v", r.Error)
	}
	f := r.Frames[0]
	if dstest.Col(f, "Time").Len() != 0 {
		t.Errorf("%d rows, want none", dstest.Col(f, "Time").Len())
	}
	if c, _ := f.Meta.Custom.(map[string]any); c["unsupported"] != true || len(f.Meta.Notices) != 1 {
		t.Errorf("meta = %+v, want the unsupported flag and a notice", f.Meta)
	}

	// An entity the source doesn't cover is not asked at all
	before := calls
	r = query(t, d, `{"queryType":"resourceHealthEvents","modelId":"/shop","entity":"nested"}`)
	if r.Error != nil || calls != before {
		t.Errorf("err = %v, calls %d -> %d, want no call", r.Error, before, calls)
	}
}

func TestModelFeaturesDropsResourceHealthPerEntity(t *testing.T) {
	calls := 0
	d := ds(core.Env{Sources: healthmodels.Sources{rhSource{dstest.Source{Prefix: "/", Model: "shop"}, &calls}}})
	features := func(q string) string {
		r := query(t, d, q)
		if r.Error != nil {
			t.Fatal(r.Error)
		}
		var all []string
		for _, f := range r.Frames[0].Fields {
			for i := 0; i < f.Len(); i++ {
				all = append(all, f.At(i).(string))
			}
		}
		return strings.Join(all, ",")
	}
	if got := features(`{"queryType":"modelFeatures","modelId":"/shop"}`); !strings.Contains(got, "resourceHealth") {
		t.Errorf("model level: %q", got)
	}
	if got := features(`{"queryType":"modelFeatures","modelId":"/shop","entity":"web"}`); !strings.Contains(got, "resourceHealth") {
		t.Errorf("covered entity: %q", got)
	}
	if got := features(`{"queryType":"modelFeatures","modelId":"/shop","entity":"nested"}`); strings.Contains(got, "resourceHealth") {
		t.Errorf("entity of a type Resource Health doesn't cover: %q", got)
	}
}
