package graph

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestSignalIssues(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(sampleEntity), &e); err != nil {
		t.Fatal(err)
	}
	// The sample has one Degraded external signal without a value; the metric and resource health are Healthy
	issues, worst := signalIssues(&e, "")
	if len(issues) != 1 || worst != "Degraded" || !strings.HasPrefix(issues[0], "probe: –") {
		t.Errorf("issues = %q, worst = %q", issues, worst)
	}
	e.Properties.SignalGroups.AzureResource.Signals[0].Status.HealthState = "Unhealthy"
	issues, worst = signalIssues(&e, "")
	if worst != "Unhealthy" || !strings.HasPrefix(issues[0], "CPU utilization: 38.5 % (> 70 % / dynamic (High))") {
		t.Errorf("unhealthy first: issues = %q, worst = %q", issues, worst)
	}
}

// The signal that carries a nested model's state is named for the model in the issues, never by its internal name
// (nestedhealthmodel-<id>), which a card's cause would read out.
func TestSignalIssuesNameTheNestedModel(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"name": "checkout", "properties": {"signalGroups": {"external": {"signals": [
		{"signalKind": "External", "name": "nestedhealthmodel-checkout", "status": {"healthState": "Unhealthy"}}]}}}}`), &e); err != nil {
		t.Fatal(err)
	}
	issues, worst := signalIssues(&e, "checkout")
	if worst != "Unhealthy" || len(issues) != 1 || !strings.HasPrefix(issues[0], "checkout (nested entity): ") || strings.Contains(issues[0], "nestedhealthmodel") {
		t.Errorf("issues = %q, worst = %q", issues, worst)
	}
}

// A nested model the sources can't resolve (no name) is still not read out by its internal signal name.
func TestSignalIssuesNameAnUnresolvedNestedModel(t *testing.T) {
	var e healthmodels.Entity
	if err := json.Unmarshal([]byte(`{"name": "checkout", "properties": {"signalGroups": {"external": {"signals": [
		{"signalKind": "External", "name": "nestedhealthmodel-0a1b", "status": {"healthState": "Degraded"}}]}}}}`), &e); err != nil {
		t.Fatal(err)
	}
	issues, worst := signalIssues(&e, "")
	if worst != "Degraded" || len(issues) != 1 || !strings.HasPrefix(issues[0], "Nested entity: ") || strings.Contains(issues[0], "nestedhealthmodel") {
		t.Errorf("issues = %q, worst = %q", issues, worst)
	}
}
