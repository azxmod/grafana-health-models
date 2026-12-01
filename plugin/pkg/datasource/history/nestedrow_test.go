package history

import (
	"context"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// rootedSource nests m/chat, whose entities are a root (not named like the model) over one child.
type rootedSource struct {
	dstest.Source
	references string
}

func (s rootedSource) NestedModel(healthmodels.Entity) (string, string) { return "m/chat", s.references }

func (s rootedSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	return []healthmodels.Entity{{Name: "chat-top"}, {Name: "chat-flow"}}, nil
}

func (s rootedSource) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	r := healthmodels.Relationship{}
	r.Properties.ParentEntityName, r.Properties.ChildEntityName = "chat-top", "chat-flow"
	return []healthmodels.Relationship{r}, nil
}

// The signal that carries a nesting entity's nested model says what opening it lists, as a child row does: that is how
// the timeline of a folded card reaches the nested entity's signals.
func TestNestedSignalRowSaysTheNestedEntity(t *testing.T) {
	d := New(&core.Env{Sources: healthmodels.Sources{rootedSource{Source: dstest.Source{Prefix: "m/", Model: "shop"}}}})
	f := timelineRow(data.NewFrame("x"), "signal", nestedSignalIcon)
	d.markNested(context.Background(), f, d.Opt().NestedModel("m/shop", healthmodels.Entity{Name: "chat-link"}))
	custom := f.Meta.Custom.(map[string]any)
	if custom["nestedModel"] != "m/chat" || custom["nestedEntity"] != "chat-top" {
		t.Errorf("nestedModel %v, nestedEntity %v", custom["nestedModel"], custom["nestedEntity"])
	}
}

// A row that nests a model says which entity of it opening the row lists: the one the entity references, or, for a
// reference to the model, the model's real root entity (never the model's name).
func TestNestedRowSaysTheNestedEntity(t *testing.T) {
	for name, c := range map[string]struct{ references, want string }{
		"an entity of the model": {"chat-flow", "chat-flow"},
		"the model's root":       {"", "chat-top"},
	} {
		d := New(&core.Env{Sources: healthmodels.Sources{rootedSource{Source: dstest.Source{Prefix: "m/", Model: "shop"}, references: c.references}}})
		f := timelineRow(data.NewFrame("x"), "child", "")
		d.nestedRow(context.Background(), "m/shop", f, healthmodels.Entity{Name: "chat-link"})
		custom := f.Meta.Custom.(map[string]any)
		if custom["nestedModel"] != "m/chat" || custom["nestedEntity"] != c.want {
			t.Errorf("%s: nestedModel %v, nestedEntity %v, want m/chat and %q", name, custom["nestedModel"], custom["nestedEntity"], c.want)
		}
	}
}
