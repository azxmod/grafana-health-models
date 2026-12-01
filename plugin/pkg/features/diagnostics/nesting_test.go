package diagnostics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
)

func TestDiagnosticsNestedModelThatCantBeRead(t *testing.T) {
	f := newDiagFixture(t)
	since := f.now.Add(-time.Hour)
	f.a.NestingProblems = func(context.Context) []evaluator.NestingProblem {
		return []evaluator.NestingProblem{
			{ModelID: modelOwned, Entity: "azure-shop", Label: "Azure shop", Nests: "example-shop", Since: since,
				Reason: "the health model example-shop (Azure Monitor) can't be read: 403 Forbidden"},
			{ModelID: "custom/elsewhere", Entity: "x", Label: "X", Nests: "y", Reason: "not a model of the list"},
		}
	}
	id := "nesting-" + modelOwned + "-azure-shop"
	l := has(t, f.get(t, "Editor", "").Lines, id)
	if l.Area != areaEntities || l.Severity != sevWarning || l.Entity != "Azure shop" || l.ModelName != "Owned" ||
		!strings.Contains(l.What, "Azure shop stands for the health model example-shop") || !strings.Contains(l.What, "403 Forbidden") {
		t.Errorf("line = %+v", l)
	}
	for _, got := range lineIDs(f.get(t, "Editor", "").Lines) {
		if strings.HasPrefix(got, "nesting-") && got != id {
			t.Errorf("a line for a model that isn't listed: %s", got)
		}
	}
	// Someone who may not read errors sees the line without the reason
	if l := has(t, f.get(t, "Viewer", "").Lines, id); strings.Contains(l.What, "403") {
		t.Errorf("viewer sees the error: %s", l.What)
	}
}
