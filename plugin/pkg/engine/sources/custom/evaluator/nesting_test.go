package evaluator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// outerModel is the model "outer" with one entity, "inner", that nests another model as the argument says.
func outerModel(nests string) string {
	return "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: outer\nentities:\n  - name: outer\n" +
		"  - name: inner\n    nests: { " + nests + " }\nrelationships:\n  - { parent: outer, child: inner }\n"
}

func TestNestedModelsRollUp(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "base.yaml", model("base"))
	write(t, dir, "outer.yaml", outerModel("model: base"))
	src, _ := newSource(dir)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	value := 0.0
	ev := NewEvaluator(src, func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		return []float64{value}, nil
	}, &fakeStore{})
	ev.now = func() time.Time { return now }
	ctx := context.Background()
	state := func(model, entity string) string {
		st, err := ev.States(ctx, model)
		if err != nil {
			t.Fatalf("%s: %v", model, err)
		}
		return st[entity].State
	}

	ev.Step(ctx)
	if state("outer", "inner") != "Healthy" || state("outer", "outer") != "Healthy" {
		t.Fatalf("healthy: inner %s, outer %s", state("outer", "inner"), state("outer", "outer"))
	}
	// The nested state shows as the nesting entity's nested signal
	st, _ := ev.States(ctx, "outer")
	if s := st["inner"].Signals[format.NestedSignal("inner")]; s.HealthState != "Healthy" {
		t.Errorf("nested signal = %+v", s)
	}

	value = 2 // base's web is Unhealthy above 1
	now = now.Add(time.Minute + time.Second)
	ev.Step(ctx)
	if state("base", "base") != "Unhealthy" || state("outer", "inner") != "Unhealthy" || state("outer", "outer") != "Unhealthy" {
		t.Fatalf("unhealthy: base %s, inner %s, outer %s", state("base", "base"), state("outer", "inner"), state("outer", "outer"))
	}
	_, tr, _, _ := ev.EntityHistory(ctx, "outer", "inner", now.Add(-time.Hour), now)
	if len(tr) != 2 || tr[1].NewState != "Unhealthy" || tr[1].Reason != "web" {
		t.Errorf("history = %+v", tr)
	}
	// The root names the failing child, not "Dependencies"
	_, tr, _, _ = ev.EntityHistory(ctx, "outer", "outer", now.Add(-time.Hour), now)
	if len(tr) != 2 || tr[1].Reason != "inner" {
		t.Errorf("root history = %+v", tr)
	}
}

func TestNestedEntityAndMissingModel(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "base.yaml", model("base"))
	write(t, dir, "outer.yaml", outerModel("model: base, entity: web"))
	write(t, dir, "lost.yaml", "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: lost\nentities:\n  - name: lost\n  - name: gone\n    nests: { model: nowhere }\n  - name: noent\n    nests: { model: base, entity: nope }\nrelationships:\n  - { parent: lost, child: gone }\n  - { parent: lost, child: noent }\n")
	src, _ := newSource(dir)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	ev := NewEvaluator(src, func(context.Context, healthmodels.DatasourceRef, json.RawMessage, time.Time, time.Time) ([]float64, error) {
		return []float64{2}, nil
	}, &fakeStore{})
	ev.now = func() time.Time { return now }
	ev.Step(context.Background())
	st, err := ev.States(context.Background(), "outer")
	if err != nil || st["inner"].State != "Unhealthy" {
		t.Errorf("one entity: %v %v", st["inner"], err)
	}
	st, err = ev.States(context.Background(), "lost")
	if err != nil || st["gone"].State != "Unknown" || st["noent"].State != "Unknown" || st["lost"].State != "Unknown" {
		t.Errorf("missing: %v %v", st, err)
	}
	if e := st["gone"].Signals[format.NestedSignal("gone")].Error; e == "" {
		t.Error("the nested signal says why it is Unknown")
	}
}
