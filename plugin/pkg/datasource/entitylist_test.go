package datasource

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The entity variable leaves the model's root out (the root is the model: All says it).
func TestEntityListExcludesTheRoot(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}}})
	all := query(t, d, `{"queryType":"entityList","modelId":"/shop"}`)
	if all.Error != nil || dstest.Col(all.Frames[0], "text").Len() != 1 {
		t.Fatalf("the list = %v %v, want the one entity", all.Frames, all.Error)
	}
	without := query(t, d, `{"queryType":"entityList","modelId":"/shop","excludeRoot":"true"}`)
	if without.Error != nil || dstest.Col(without.Frames[0], "text").Len() != 0 {
		t.Errorf("excludeRoot left %d entities, want none (the only entity is the root)", dstest.Col(without.Frames[0], "text").Len())
	}
}

// A header of an entity with no resource type has no type: the page shows no Resource type fact for it.
func TestEntityHeaderNoTypeWithoutResource(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "/", Model: "shop"}}})
	r := query(t, d, `{"queryType":"entityHeader","modelId":"/shop","entity":"web"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	typ, _ := r.Frames[0].FieldByName("Type")
	if got := typ.At(0).(string); got != "" {
		t.Errorf("type = %q, want none", got)
	}
	if m, _ := r.Frames[0].FieldByName("Model"); m.At(0).(string) != "/shop" {
		t.Errorf("model = %v", m.At(0))
	}
}

// resourceSource is a source with Resource Health, as Azure's: its entities are resources.
type resourceSource struct{ dstest.Source }

func (resourceSource) ResourceHealthEvents(context.Context, string, time.Time, time.Time) ([]healthmodels.ResourceHealthEvent, error) {
	return nil, nil
}

// The header says whether the model's source has resources, so a custom model's header leaves their facts out.
func TestEntityHeaderSaysWhetherTheSourceHasResources(t *testing.T) {
	for name, c := range map[string]struct {
		src  healthmodels.Source
		want bool
	}{
		"custom-like": {dstest.Source{Prefix: "/", Model: "shop"}, false},
		"azure-like":  {resourceSource{dstest.Source{Prefix: "/", Model: "shop"}}, true},
	} {
		d := ds(core.Env{Sources: healthmodels.Sources{c.src}})
		r := query(t, d, `{"queryType":"entityHeader","modelId":"/shop","entity":"web"}`)
		if r.Error != nil {
			t.Fatal(r.Error)
		}
		f, _ := r.Frames[0].FieldByName("Resources")
		if got := f.At(0).(bool); got != c.want {
			t.Errorf("%s: Resources = %v, want %v", name, got, c.want)
		}
	}
}
