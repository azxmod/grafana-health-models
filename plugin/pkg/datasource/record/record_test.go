package record

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// copierSource is a source that keeps its own history: two entities, the second a commitment under the root.
type copierSource struct{ dstest.Source }

func (copierSource) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	var root, web healthmodels.Entity
	root.Name, root.Properties.HealthState = "shop", "Healthy"
	web.Name, web.Properties.HealthState = "web", "Degraded"
	objective := 99.0
	web.Properties.HealthObjective = &objective
	v := 7.5
	web.Properties.SignalGroups.External = &struct {
		Signals []healthmodels.Signal `json:"signals"`
	}{Signals: []healthmodels.Signal{{Name: "latency", Status: healthmodels.SignalStatus{HealthState: "Degraded", Value: &v}}}}
	return []healthmodels.Entity{root, web}, nil
}

func (copierSource) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	var r healthmodels.Relationship
	r.Properties.ParentEntityName, r.Properties.ChildEntityName = "shop", "web"
	return []healthmodels.Relationship{r}, nil
}

func (copierSource) SourceEntityHistory(_ context.Context, _, _ string, from, _ time.Time) (string, []healthmodels.Transition, string, error) {
	return "Healthy", []healthmodels.Transition{{OccurredAt: from.Add(time.Minute), PreviousState: "Healthy", NewState: "Degraded", Reason: "Latency"}}, "Degraded", nil
}

func (copierSource) SignalHistory(_ context.Context, _, _, _ string, from, _ time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	v := 7.5
	return []healthmodels.SignalPoint{{OccurredAt: from.Add(time.Minute), HealthState: "Degraded", Value: &v}}, healthmodels.Stats{}, nil
}

func recordViews() *Views {
	return New(&core.Env{Sources: healthmodels.Sources{copierSource{dstest.Source{Prefix: "az/", Model: "shop"}}}})
}

func TestRecordModelsAreTheSourcesWithOwnHistory(t *testing.T) {
	// a source without history to copy (custom) isn't listed
	d := New(&core.Env{Sources: healthmodels.Sources{dstest.Source{Prefix: "custom/", Model: "x"}, copierSource{dstest.Source{Prefix: "az/", Model: "shop"}}}})
	r := dstest.Query(t, d.Handlers(), `{"queryType":"recordModels"}`)
	if r.Error != nil || len(r.Frames) != 1 || dstest.Col(r.Frames[0], "model").Len() != 1 || dstest.Col(r.Frames[0], "model").At(0) != "az/shop" {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
	if r := dstest.Query(t, d.Handlers(), `{"queryType":"recordEntities","modelId":"custom/x"}`); r.Error == nil {
		t.Error("a model whose source records its own history was copied")
	}
}

func TestRecordEntitiesAndHistory(t *testing.T) {
	d := recordViews()
	r := dstest.Query(t, d.Handlers(), `{"queryType":"recordEntities","modelId":"az/shop"}`)
	if r.Error != nil || len(r.Frames) != 2 {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
	ents, sigs := r.Frames[0], r.Frames[1]
	if ents.Name != "entities" || ents.Rows() != 2 || dstest.Col(ents, "entity").At(1) != "web" || dstest.Col(ents, "parent").At(1) != "shop" || dstest.Col(ents, "state").At(1) != "Degraded" ||
		dstest.Col(ents, "commitment").At(0) != false || dstest.Col(ents, "commitment").At(1) != true {
		t.Errorf("entities = %v", ents)
	}
	if obj := dstest.Col(ents, "objective").At(1).(*float64); obj == nil || *obj != 99 {
		t.Errorf("objective = %v", dstest.Col(ents, "objective").At(1))
	}
	if sigs.Name != "signals" || sigs.Rows() != 1 || dstest.Col(sigs, "entity").At(0) != "web" || dstest.Col(sigs, "signal").At(0) != "latency" || dstest.Col(sigs, "state").At(0) != "Degraded" {
		t.Errorf("signals = %v", sigs)
	}

	r = dstest.Query(t, d.Handlers(), `{"queryType":"recordHistory","modelId":"az/shop","entity":"web"}`)
	if r.Error != nil || len(r.Frames) != 2 || dstest.Col(r.Frames[0], "state").At(0) != "Healthy" || r.Frames[1].Rows() != 1 || dstest.Col(r.Frames[1], "reason").At(0) != "Latency" {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
	r = dstest.Query(t, d.Handlers(), `{"queryType":"recordHistory","modelId":"az/shop","entity":"web","signal":"latency"}`)
	if r.Error != nil || len(r.Frames) != 1 || r.Frames[0].Name != "signal" || dstest.Col(r.Frames[0], "state").At(0) != "Degraded" {
		t.Fatalf("%v %v", r.Error, r.Frames)
	}
}
