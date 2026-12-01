package datasource

import (
	"context"
	"errors"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// barSource is three models whose entity names hold the key separator at every level: top's "a|b" nests mid, whose "c|d"
// nests low, which has "e|f".
type barSource struct{ dstest.Source }

func (barSource) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	names := map[string][]string{"m/top": {"top|root", "a|b"}, "m/mid": {"c|d", "x|y"}, "m/low": {"e|f"}}[id]
	var out []healthmodels.Entity
	for _, n := range names {
		out = append(out, healthmodels.Entity{Name: n})
	}
	return out, nil
}

func (barSource) NestedModel(e healthmodels.Entity) (string, string) {
	return map[string]string{"a|b": "m/mid", "c|d": "m/low"}[e.Name], ""
}

// A click on a card whose entity has the separator in its name resolves, at every level of nesting: the key is read
// against the models' entity names.
func TestResolveNamesWithBars(t *testing.T) {
	env := &core.Env{Sources: healthmodels.Sources{barSource{dstest.Source{Prefix: "m/", Model: "x"}}}}
	ctx := context.Background()
	for _, c := range []struct{ id, model, entity string }{
		{"top|root", "m/top", "top|root"},
		{"a|b|x|y", "m/mid", "x|y"},
		{"a|b|c|d|e|f", "m/low", "e|f"},
	} {
		if m, e, err := env.ResolveEntity(ctx, "m/top", c.id); err != nil || m != c.model || e != c.entity {
			t.Errorf("%q = %q %q %v, want %q %q", c.id, m, e, err, c.model, c.entity)
		}
	}
	q, err := env.ResolvePaths(ctx, core.Query{ModelID: "m/top", Entities: []string{"a|b|x|y", "a|b|c|d"}})
	if err != nil || q.ModelID != "m/mid" || q.Entities[0] != "x|y" || q.Entities[1] != "c|d" {
		t.Errorf("entities = %+v %v", q, err)
	}
	q, err = env.ResolvePaths(ctx, core.Query{ModelID: "m/top", Entity: "a|b|c|d|e|f"})
	if err != nil || q.ModelID != "m/low" || q.Entity != "e|f" || q.ViaModel != "m/top" {
		t.Errorf("query = %+v %v", q, err)
	}
	// a name with a bar that is not an entity, nor a way into a nested model, leads nowhere
	if _, _, err := env.ResolveEntity(ctx, "m/top", "top|nothing"); err == nil {
		t.Error("a key that leads nowhere resolved")
	}
}

// snapshotSource lists the entities of its poll's snapshot, and has one more that it reads itself (added since the poll).
type snapshotSource struct {
	dstest.Source
	reads *int
}

func (snapshotSource) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	if id == "m/top" {
		return []healthmodels.Entity{{Name: "top"}}, nil
	}
	return []healthmodels.Entity{{Name: "inner"}}, nil
}

func (s snapshotSource) Entity(_ context.Context, id, name string) (*healthmodels.Entity, error) {
	*s.reads++
	if id == "m/top" && name != "fresh" && name != "top" {
		return nil, errors.New("not found")
	}
	return &healthmodels.Entity{Name: name}, nil
}

func (snapshotSource) NestedModel(e healthmodels.Entity) (string, string) {
	if e.Name == "fresh" {
		return "m/inner", ""
	}
	return "", ""
}

// A key through a nesting entity the snapshot does not list yet is read from the source, instead of failing until the next poll.
func TestResolveReadsAnEntityTheSnapshotLacks(t *testing.T) {
	reads := 0
	env := &core.Env{Sources: healthmodels.Sources{snapshotSource{dstest.Source{Prefix: "m/", Model: "x"}, &reads}}}
	m, e, err := env.ResolveEntity(context.Background(), "m/top", "fresh|leaf")
	if err != nil || m != "m/inner" || e != "leaf" {
		t.Errorf("fresh|leaf = %q %q %v, want leaf of m/inner", m, e, err)
	}
	if reads == 0 {
		t.Error("the entity the snapshot lacks was not read")
	}
	// one that is listed is not read again
	reads = 0
	if _, _, err := env.ResolveEntity(context.Background(), "m/top", "top|x"); err == nil || reads != 0 {
		t.Errorf("top|x: err %v, %d reads; want an error (top nests nothing) without a read", err, reads)
	}
}
