package states

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// causeModels is a shop with a nesting entity (Payments, nests "pay"), whose root Payments top has a nesting
// entity too (Gateway, nests "gw") with a failing entity (Baskets).
type causeModels struct{}

func entity(t *testing.T, js string) healthmodels.Entity {
	t.Helper()
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(js), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func rel(parent, child string) healthmodels.Relationship {
	r := healthmodels.Relationship{}
	r.Properties.ParentEntityName, r.Properties.ChildEntityName = parent, child
	return r
}

func (causeModels) Entities(_ context.Context, id string) ([]healthmodels.Entity, error) {
	e := func(name, state string) healthmodels.Entity {
		x := healthmodels.Entity{Name: name}
		x.Properties.DisplayName, x.Properties.HealthState = name, state
		return x
	}
	switch id {
	case "shop":
		return []healthmodels.Entity{e("Shop", "Unhealthy"), e("Checkout", "Unhealthy"), e("Web", "Healthy"), e("Payments", "Unhealthy")}, nil
	case "pay":
		return []healthmodels.Entity{e("Payments top", "Unhealthy"), e("Gateway", "Unhealthy")}, nil
	case "gw":
		return []healthmodels.Entity{e("Gateway root", "Unhealthy"), e("Baskets", "Unhealthy"), e("Cache", "Healthy")}, nil
	}
	return nil, nil
}

func (causeModels) Relationships(_ context.Context, id string) ([]healthmodels.Relationship, error) {
	switch id {
	case "shop":
		return []healthmodels.Relationship{rel("Shop", "Checkout"), rel("Shop", "Web"), rel("Checkout", "Payments")}, nil
	case "pay":
		return []healthmodels.Relationship{rel("Payments top", "Gateway")}, nil
	case "gw":
		return []healthmodels.Relationship{rel("Gateway root", "Baskets"), rel("Gateway root", "Cache")}, nil
	}
	return nil, nil
}

func (causeModels) NestedModel(id string, e healthmodels.Entity) (string, string) {
	switch {
	case id == "shop" && e.Name == "Payments":
		return "pay", ""
	case id == "pay" && e.Name == "Gateway":
		return "gw", ""
	}
	return "", ""
}

func (causeModels) ModelName(id string) string { return id }

func TestCauseNamesTheFailingEntity(t *testing.T) {
	ctx := context.Background()
	ents, _ := causeModels{}.Entities(ctx, "shop")
	byName := map[string]healthmodels.Entity{}
	for _, e := range ents {
		byName[e.Name] = e
	}
	// The nesting entity: the deepest failing entity it stands for, through the one between, never a model name
	if got := Cause(ctx, causeModels{}, "shop", byName["Payments"]); got != "Baskets, via Gateway" {
		t.Errorf("nesting entity: %q", got)
	}
	// A root or other entity: its failing children
	if got := Cause(ctx, causeModels{}, "shop", byName["Shop"]); got != "Checkout" {
		t.Errorf("root: %q", got)
	}
}

func TestCauseDoesNotNameTheNestedSignal(t *testing.T) {
	e := entity(t, `{"name":"payments","properties":{"healthState":"Unhealthy","signalGroups":{"external":{"signals":[
		{"name":"nestedhealthmodel-5091d18b","status":{"healthState":"Unhealthy"}}]}}}}`)
	if got := SignalIssues(e); got != "" {
		t.Errorf("SignalIssues = %q, want none", got)
	}
}
