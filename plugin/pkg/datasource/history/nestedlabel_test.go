package history

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// nestingSource knows a nested model whose root entity has a display name.
type nestingSource struct {
	dstest.Source
	displayName string
	missing     bool
}

func (s nestingSource) NestedModel(healthmodels.Entity) (string, string) { return "m/chat", "" }

func (s nestingSource) Entity(_ context.Context, _, name string) (*healthmodels.Entity, error) {
	if s.missing {
		return nil, errors.New("not found")
	}
	e := &healthmodels.Entity{Name: name}
	e.Properties.DisplayName = s.displayName
	return e, nil
}

// The timeline names the signal of a nested model after the model's root entity, as the graph's cards do, and falls
// back to the model's name when the root can't be read.
func TestNestedLabelIsTheRootsDisplayName(t *testing.T) {
	for name, c := range map[string]struct {
		src  nestingSource
		want string
	}{
		"display name": {nestingSource{Source: dstest.Source{Prefix: "m/", Model: "shop"}, displayName: "Chat"}, "Chat"},
		"no display":   {nestingSource{Source: dstest.Source{Prefix: "m/", Model: "shop"}}, "chat"},
		"unreadable":   {nestingSource{Source: dstest.Source{Prefix: "m/", Model: "shop"}, missing: true}, "chat"},
	} {
		d := New(&core.Env{Sources: healthmodels.Sources{c.src}})
		ref := d.Opt().NestedModel("m/shop", healthmodels.Entity{Name: "chat-flow"})
		if got := d.nestedLabel(context.Background(), ref); got != c.want {
			t.Errorf("%s: label = %q, want %q", name, got, c.want)
		}
	}
	if got := New(&core.Env{}).nestedLabel(context.Background(), core.NestedRef{}); got != "" {
		t.Errorf("no nested model: label = %q, want empty", got)
	}
}
