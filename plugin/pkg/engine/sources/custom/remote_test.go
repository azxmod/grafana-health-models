package custom

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// fakeRemote is the history of the root of example-shop, set by the test.
type fakeRemote struct {
	failing bool
	trs     []healthmodels.Transition
}

func (f fakeRemote) RootHistory(_ context.Context, id string, _, _ time.Time) (string, []healthmodels.Transition, string, error) {
	if f.failing || id != "/azure/example-shop" {
		return "", nil, "", errors.New("history unreadable")
	}
	return "Healthy", f.trs, "Unhealthy", nil
}

// fakeEvals are the evaluator's states: what it found for each nesting entity.
type fakeEvals struct{ states map[string]EntityStatus }

func (f fakeEvals) States(context.Context, string) (map[string]EntityStatus, error) {
	return f.states, nil
}
func (f fakeEvals) EntityHistory(context.Context, string, string, time.Time, time.Time) (string, []healthmodels.Transition, string, error) {
	return "Unknown", nil, "Unknown", nil
}
func (f fakeEvals) SignalHistory(context.Context, string, string, string, time.Time, time.Time) ([]healthmodels.SignalPoint, error) {
	return nil, nil
}

const crossFile = "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: outer\nentities:\n  - name: outer\n" +
	"  - name: azure-shop\n    nests: { source: azure, model: example-shop }\n  - name: lost\n    nests: { source: azure, model: nowhere }\n" +
	"  - name: both\n    nests: { source: azure, model: example-shop }\n    signals:\n      - name: s\n        datasource: { uid: testdata }\n        query: { scenarioId: random_walk }\n        evaluationRules: { unhealthyRule: { operator: GreaterThan, threshold: 1 } }\n" +
	"relationships:\n  - { parent: outer, child: azure-shop }\n  - { parent: outer, child: lost }\n  - { parent: outer, child: both }\n"

func TestNestingAModelOfAnotherSource(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	write(t, dir, "outer.yaml", crossFile)
	s := New(dir)
	at := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	tr := []healthmodels.Transition{{OccurredAt: at, PreviousState: "Healthy", NewState: "Unhealthy"}}
	from, to := at.Add(-time.Hour), at.Add(time.Hour)
	found := EntityStatus{State: "Unhealthy", NestedModel: "/azure/example-shop"}
	evals := fakeEvals{states: map[string]EntityStatus{"azure-shop": found, "both": found, "lost": {State: "Unknown"}}}
	s.SetEvaluations(evals)
	s.SetRemote(fakeRemote{trs: tr})
	entity := func(name string) healthmodels.Entity {
		e, err := s.Entity(ctx, "custom/outer", name)
		if err != nil {
			t.Fatal(err)
		}
		return *e
	}

	// The model the evaluator found is the one the entity nests; none found, none nested
	if id, e := s.NestedModel(entity("azure-shop")); id != "/azure/example-shop" || e != "" {
		t.Errorf("found: %q %q", id, e)
	}
	if id, _ := s.NestedModel(entity("lost")); id != "" {
		t.Errorf("not found: %q", id)
	}

	// An entity that is only the nested model has its history from the recorded copy, also from before it was added
	start, trs, end, err := s.EntityHistory(ctx, "custom/outer", "azure-shop", from, to)
	if err != nil || start != "Healthy" || len(trs) != 1 || trs[0].NewState != "Unhealthy" || end != "Unhealthy" {
		t.Errorf("history = %q %v %q %v", start, trs, end, err)
	}
	// One with signals of its own (or children), one that wasn't found, and a history that can't be read keep the
	// evaluator's
	for _, name := range []string{"both", "lost", "outer"} {
		if start, trs, _, _ := s.EntityHistory(ctx, "custom/outer", name, from, to); start != "Unknown" || trs != nil {
			t.Errorf("%s: %q %v", name, start, trs)
		}
	}
	s.SetRemote(fakeRemote{failing: true})
	if start, _, _, _ := s.EntityHistory(ctx, "custom/outer", "azure-shop", from, to); start != "Unknown" {
		t.Errorf("unreadable history: %q", start)
	}

	// The nested signal's history is the root's changes
	s.SetRemote(fakeRemote{trs: tr})
	pts, _, err := s.SignalHistory(ctx, "custom/outer", "azure-shop", "nestedhealthmodel-azure-shop", from, to)
	if err != nil || len(pts) != 2 || pts[0].HealthState != "Healthy" || pts[1].HealthState != "Unhealthy" {
		t.Errorf("signal history = %+v %v", pts, err)
	}

	// While the model can't be read the recorded state isn't its state: Unknown from when it went, in both
	since := at.Add(30 * time.Minute)
	evals.states["azure-shop"] = EntityStatus{State: "Unknown", NestedModel: "/azure/example-shop", NestedSince: since}
	start, trs, end, _ = s.EntityHistory(ctx, "custom/outer", "azure-shop", from, to)
	if start != "Healthy" || end != "Unknown" || len(trs) != 2 || trs[1].NewState != "Unknown" || !trs[1].OccurredAt.Equal(since) {
		t.Errorf("unreadable since %s: %q %+v %q", since, start, trs, end)
	}
	if pts, _, _ = s.SignalHistory(ctx, "custom/outer", "azure-shop", "nestedhealthmodel-azure-shop", from, to); len(pts) != 3 || pts[2].HealthState != "Unknown" {
		t.Errorf("signal history = %+v", pts)
	}
	// unreadable before the range began: Unknown throughout
	evals.states["azure-shop"] = EntityStatus{State: "Unknown", NestedModel: "/azure/example-shop", NestedSince: from.Add(-time.Minute)}
	if start, trs, end, _ = s.EntityHistory(ctx, "custom/outer", "azure-shop", from, to); start != "Unknown" || end != "Unknown" || len(trs) != 0 {
		t.Errorf("unreadable before the range: %q %v %q", start, trs, end)
	}
}
