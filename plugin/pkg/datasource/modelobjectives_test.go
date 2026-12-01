package datasource

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// objectiveSource has three commitments: ok (objective 90, always Healthy), bad (objective 90, always Unhealthy) and
// loose (no objective).
type objectiveSource struct{ dstest.Source }

func (objectiveSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	var entities []healthmodels.Entity
	err := json.Unmarshal([]byte(`[{"name": "shop", "properties": {"healthState": "Healthy"}},
		{"name": "ok", "properties": {"healthObjective": 90}},
		{"name": "bad", "properties": {"healthObjective": 90}},
		{"name": "loose", "properties": {}}]`), &entities)
	return entities, err
}

func (objectiveSource) EntityHistory(_ context.Context, _, entity string, _, _ time.Time) (string, []healthmodels.Transition, string, error) {
	if entity == "bad" {
		return "Unhealthy", nil, "Unhealthy", nil
	}
	return "Healthy", nil, "Healthy", nil
}

func TestModelObjectivesCountsCommitmentsPerModel(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{
		objectiveSource{dstest.Source{Prefix: "/", Model: "shop"}},
		everywhereSource{dstest.Source{Prefix: "custom/", Model: "demo"}},
	}})
	r := query(t, d, `{"queryType":"modelObjectives"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	if f.Rows() != 2 {
		t.Fatalf("rows = %d, want one per model", f.Rows())
	}
	got := map[string][3]int64{}
	for i := 0; i < f.Rows(); i++ {
		got[dstest.Col(f, "id").At(i).(string)] = [3]int64{dstest.Col(f, "Commitments met").At(i).(int64), dstest.Col(f, "Commitments missed").At(i).(int64), dstest.Col(f, "Commitments not measured").At(i).(int64)}
	}
	// met, missed, not measured: an entity without an objective (loose) is no commitment
	if got["/shop"] != [3]int64{1, 1, 0} || got["custom/demo"] != [3]int64{1, 0, 0} {
		t.Errorf("counts = %v; want shop 1/1/0, demo 1/0/0", got)
	}
}
