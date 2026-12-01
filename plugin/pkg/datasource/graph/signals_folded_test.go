package graph

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The signals of an entity that only nests (a card the graph folds) are followed by the signals of the entity it nests,
// each with that entity's name; an entity with signals of its own is not extended.
func TestSignalsOfAFoldedCardIncludeTheNestedEntitys(t *testing.T) {
	use := ent("use", "SQL elastic pool", false, &healthmodels.Nesting{ModelID: "custom/back", Entity: "pool"})
	w := foldWorld(use)
	pool := &w.ents["custom/back"][1]
	if err := json.Unmarshal([]byte(`{"external": {"signals": [{"signalKind": "External", "name": "cpu", "displayName": "CPU"}]}}`), &pool.Properties.SignalGroups); err != nil {
		t.Fatal(err)
	}
	d := viewsOf(w)
	frames, err := d.signals(context.Background(), core.Query{ModelID: "custom/front", Entity: "use"}, backend.DataQuery{})
	if err != nil {
		t.Fatal(err)
	}
	f := frames[0]
	if f.Rows() != 1 || dstest.Col(f, "Name").At(0) != "CPU" || dstest.Col(f, "Entity").At(0) != "Elastic pool" {
		t.Errorf("folded card's signals: %d rows, %v of %v", f.Rows(), dstest.Col(f, "Name").At(0), dstest.Col(f, "Entity").At(0))
	}
	frames, err = d.signals(context.Background(), core.Query{ModelID: "custom/back", Entity: "pool"}, backend.DataQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if frames[0].Rows() != 1 || dstest.Col(frames[0], "Entity").At(0) != "" {
		t.Errorf("an entity's own signals: %d rows", frames[0].Rows())
	}
}

func (w world) Entity(_ context.Context, id, name string) (*healthmodels.Entity, error) {
	for i := range w.ents[id] {
		if w.ents[id][i].Name == name {
			return &w.ents[id][i], nil
		}
	}
	return nil, errors.New("no entity " + name)
}
