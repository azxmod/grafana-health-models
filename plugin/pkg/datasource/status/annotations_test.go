package status

import (
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestAnnotationsFrame(t *testing.T) {
	at := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	f := annotationsFrame([]healthmodels.Annotation{
		{Time: at, Entity: "web", Title: "Web frontend", Text: "Deployed", Tags: map[string]string{"env": "prod", "a,b": "c", "release": ""}},
		{Time: at.Add(time.Minute), Entity: "db", Tags: map[string]string{"k": "v"}},
	})

	want := []string{"time", "timeEnd", "title", "text", "tags", "entity"}
	if len(f.Fields) != len(want) {
		t.Fatalf("fields = %d", len(f.Fields))
	}
	for i, name := range want {
		if f.Fields[i].Name != name {
			t.Errorf("field %d = %q, want %q", i, f.Fields[i].Name, name)
		}
	}
	if dstest.Col(f, "time").Type() != data.FieldTypeTime {
		t.Errorf("time field type = %v", dstest.Col(f, "time").Type())
	}
	row := func(i int) []string {
		return []string{dstest.Col(f, "title").At(i).(string), dstest.Col(f, "text").At(i).(string), dstest.Col(f, "tags").At(i).(string)}
	}
	if got := row(0); got[0] != "Web frontend" || got[1] != "Deployed" || got[2] != "azx-entity:web,a;b=c,env=prod,release" {
		t.Errorf("row 0 = %q", got)
	}
	// No display name known: the entity's name; no text: the tags
	if got := row(1); got[0] != "db" || got[1] != "k=v" || got[2] != "azx-entity:db,k=v" {
		t.Errorf("row 1 = %q", got)
	}
}

func TestAnnotationsFrameEmpty(t *testing.T) {
	if f := annotationsFrame(nil); len(f.Fields) != 6 || f.Rows() != 0 {
		t.Errorf("empty frame = %d fields, %d rows", len(f.Fields), f.Rows())
	}
}
