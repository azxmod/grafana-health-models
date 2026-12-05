package core_test

import (
	"context"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// computing is a source of a small graph (root over checkout and search, checkout over db) whose objectives the
// datasource computes (healthmodels.ObjectiveExcluder).
type computing struct{ dstest.Source }

func (computing) ExcludesMaintenance() {}

func (computing) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	return []healthmodels.Entity{{Name: "root"}, {Name: "checkout"}, {Name: "search"}, {Name: "db"}}, nil
}

func (computing) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	rel := func(p, c string) healthmodels.Relationship {
		r := healthmodels.Relationship{Name: p + "-" + c}
		r.Properties.ParentEntityName, r.Properties.ChildEntityName = p, c
		return r
	}
	return []healthmodels.Relationship{rel("root", "checkout"), rel("root", "search"), rel("checkout", "db")}, nil
}

func envWith(src healthmodels.Source, w maintenance.Window) *core.Env {
	return &core.Env{Sources: healthmodels.Sources{src}, Maintenance: dstest.Windows{w}}
}

func TestObjectiveGapsAreTheWindowsOfASourceThatComputesItsObjectives(t *testing.T) {
	now := time.Now()
	w := maintenance.Window{ID: "w", Start: now.Add(-3 * time.Hour), End: now.Add(-2 * time.Hour),
		Targets: []maintenance.Target{{ModelID: "x/shop"}}}
	from, to := now.Add(-4*time.Hour), now
	custom := envWith(computing{dstest.Source{Prefix: "x/", Model: "shop"}}, w)
	gaps := custom.ObjectiveGaps(context.Background(), "x/shop", from, to)
	if len(gaps["checkout"]) != 1 || !gaps["checkout"][0].From.Equal(w.Start) {
		t.Fatalf("gaps = %v", gaps)
	}
	entities := []healthmodels.Entity{{Name: "checkout"}}
	if got := core.LeftOut(gaps, entities, from, to)["checkout"]; got != time.Hour {
		t.Errorf("left out = %v, want 1h", got)
	}
	// A window outside the range leaves nothing out
	later := custom.ObjectiveGaps(context.Background(), "x/shop", now.Add(-time.Hour), to)
	if got := core.LeftOut(later, entities, now.Add(-time.Hour), to); len(got) != 0 {
		t.Errorf("left out of a later range = %v", got)
	}
	// Azure computes its own: a source without the interface keeps its objectives
	azure := envWith(dstest.Source{Prefix: "x/", Model: "shop"}, w)
	if gaps := azure.ObjectiveGaps(context.Background(), "x/shop", from, to); gaps != nil {
		t.Errorf("gaps for a source that doesn't compute its objectives = %v", gaps)
	}
}

func TestAChosenEntityLeavesTimeOutForWhatIsBelowItAndNotItsSiblings(t *testing.T) {
	now := time.Now()
	w := maintenance.Window{ID: "w", Start: now.Add(-3 * time.Hour), End: now.Add(-2 * time.Hour),
		Targets: []maintenance.Target{{ModelID: "x/shop", Entities: []maintenance.TargetEntity{{Name: "checkout"}}}}}
	env := envWith(computing{dstest.Source{Prefix: "x/", Model: "shop"}}, w)
	gaps := env.ObjectiveGaps(context.Background(), "x/shop", now.Add(-4*time.Hour), now)
	for _, name := range []string{"checkout", "db"} {
		if len(gaps[name]) != 1 {
			t.Errorf("%s: gaps = %v, want the window", name, gaps[name])
		}
	}
	for _, name := range []string{"search", "root"} {
		if len(gaps[name]) != 0 {
			t.Errorf("%s: gaps = %v, want none", name, gaps[name])
		}
	}
}

func TestAWindowOverTheWholeRangeLeavesNothingKnown(t *testing.T) {
	from := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	to := from.Add(4 * time.Hour)
	down := []healthmodels.Transition{{OccurredAt: from.Add(time.Hour), NewState: "Unhealthy"}}
	st := states.StateDurations(from, to, "Healthy", down, []states.Interval{{From: from.Add(-time.Hour), To: to.Add(time.Hour)}})
	if got, ok := st.Achieved(); ok {
		t.Errorf("achieved = %v with every minute left out, want none", got)
	}
}
