package datasource

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// watchedSource has a model with commitments and alerted entities, one that doesn't post, and one that can't be read.
type watchedSource struct{ dstest.Source }

func (watchedSource) Models(context.Context) ([]healthmodels.Model, error) {
	return []healthmodels.Model{{ID: "/shop", Name: "shop"}, {ID: "/quiet", Name: "quiet"}, {ID: "/broken", Name: "broken"}}, nil
}

func (watchedSource) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	if id == "/broken" {
		return nil, errors.New("forbidden")
	}
	var entities []healthmodels.Entity
	err := json.Unmarshal([]byte(`[
		{"name": "checkout", "properties": {"healthState": "Degraded", "healthObjective": 99, "alerts": {"unhealthy": {}}}},
		{"name": "orders", "properties": {"healthState": "Healthy", "alerts": {"unhealthy": {}}}},
		{"name": "search", "properties": {"healthState": "Healthy", "healthObjective": 99}}]`), &entities)
	return entities, err
}

// everywhereSource alerts from the states, with one commitment among three entities, which defines alerts (like a custom model).
type everywhereSource struct{ dstest.Source }

var _ healthmodels.AlertsFromStates = everywhereSource{}

func (everywhereSource) RaisesAlertsFromStates() {}
func (everywhereSource) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (everywhereSource) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return nil, nil
}
func (everywhereSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	var entities []healthmodels.Entity
	err := json.Unmarshal([]byte(`[{"name": "shop"}, {"name": "web"},
		{"name": "checkout", "properties": {"healthObjective": 99, "alerts": {"unhealthy": {"severity": "Sev1"}}}}]`), &entities)
	return entities, err
}

// A source that alerts from the states counts the entities that define alerts, as Azure does.
func TestModelStatusCountsAlertsOfASourceThatAlertsFromStates(t *testing.T) {
	d := ds(core.Env{Sources: healthmodels.Sources{everywhereSource{dstest.Source{Prefix: "custom/", Model: "demo"}}, watchedSource{dstest.Source{Prefix: "/", Model: "shop"}}}})
	r := query(t, d, `{"queryType":"modelStatus"}`)
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	f := r.Frames[0]
	got := map[string][2]int64{}
	for i := 0; i < f.Rows(); i++ {
		got[dstest.Col(f, "Model").At(i).(string)] = [2]int64{dstest.Col(f, "Commitments").At(i).(int64), dstest.Col(f, "Entities with alerts").At(i).(int64)}
	}
	// commitments, entities with alerts
	if got["demo"] != [2]int64{1, 1} || got["shop"] != [2]int64{2, 2} {
		t.Errorf("counts = %v; want demo 1/1 and shop 2/2 (the entities that define alerts)", got)
	}
}
