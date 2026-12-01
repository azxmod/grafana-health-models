package custom

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

func TestUserAnnotationsFilter(t *testing.T) {
	at := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	ms := func(d time.Duration) int64 { return at.Add(d).UnixMilli() }
	raw := []GrafanaAnnotation{
		{Time: ms(time.Minute), Text: "later", Tags: []string{"azx-model:shop", "azx-entity:web", "deploy=2.4.1", "release"}},
		{Time: ms(0), Text: "earlier", Tags: []string{"azx-entity:web", "azx-model:shop"}},
		{Time: ms(0), Text: "another entity", Tags: []string{"azx-model:shop", "azx-entity:db"}},
		{Time: ms(0), Text: "another model", Tags: []string{"azx-model:other", "azx-entity:web"}},
		{Time: ms(0), Text: "no entity", Tags: []string{"azx-model:shop"}},
		{Time: ms(0), Text: "untagged", Tags: nil},
	}
	all := UserAnnotations("shop", "", raw)
	if len(all) != 3 || all[0].Text != "earlier" || all[2].Text != "later" {
		t.Fatalf("model = %+v", all)
	}
	if got := all[2].Tags; len(got) != 2 || got["deploy"] != "2.4.1" || got["release"] != "" {
		t.Errorf("tags = %v", got)
	}
	web := UserAnnotations("shop", "web", raw)
	if len(web) != 2 || web[0].Entity != "web" || web[1].Entity != "web" {
		t.Errorf("entity = %+v", web)
	}
}

type fakeReader struct {
	model, entity string
	list          []GrafanaAnnotation
}

func (f *fakeReader) GrafanaAnnotations(_ context.Context, model, entity string, _, _ time.Time) ([]GrafanaAnnotation, error) {
	f.model, f.entity = model, entity
	return f.list, nil
}

func TestMaintenanceAnnotationsAreNotNotes(t *testing.T) {
	raw := []GrafanaAnnotation{{Time: 1, Text: "Maintenance", Tags: []string{"azx-model:shop", "azx-entity:web", "kind=maintenance", "azx-window:w1"}}}
	if got := UserAnnotations("shop", "", raw); len(got) != 0 {
		t.Errorf("a maintenance window's annotation is a note: %v", got)
	}
}

func TestSourceAnnotations(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shop.yaml", model("shop"))
	src := New(dir)
	ctx := context.Background()
	now := time.Now()
	id := format.Prefix + "shop"
	if list, err := src.Annotations(ctx, id, "", now.Add(-time.Hour), now); err != nil || len(list) != 0 {
		t.Errorf("without a reader: %v, %v", list, err)
	}
	r := &fakeReader{list: []GrafanaAnnotation{{Time: now.UnixMilli(), Text: "x", Tags: []string{"azx-model:shop", "azx-entity:web"}}}}
	src.SetAnnotationReader(r)
	list, err := src.Annotations(ctx, id, "web", now.Add(-time.Hour), now)
	if err != nil || len(list) != 1 || r.model != "shop" || r.entity != "web" {
		t.Errorf("list = %v, %v; asked %q %q", list, err, r.model, r.entity)
	}
	if _, err := src.Annotations(ctx, id, "nope", now.Add(-time.Hour), now); err == nil {
		t.Error("an unknown entity was accepted")
	}
	if _, err := src.Annotations(ctx, format.Prefix+"nope", "", now.Add(-time.Hour), now); err == nil {
		t.Error("an unknown model was accepted")
	}
}
