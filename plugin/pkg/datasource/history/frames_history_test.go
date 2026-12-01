package history

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestWithEntityLabel(t *testing.T) {
	end := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	f := withEntityLabel(stepFrame("· Checkout", []healthmodels.SignalPoint{{OccurredAt: end.Add(-time.Hour), HealthState: "Healthy"}}, end), "checkout")
	state := dstest.Col(f, "State")
	if state.Labels["entity"] != "checkout" {
		t.Fatalf("State labels = %v", state.Labels)
	}
	if dstest.Col(f, "Time").Labels != nil {
		t.Errorf("Time has labels %v", dstest.Col(f, "Time").Labels)
	}
	if state.Config.DisplayNameFromDS != "· Checkout" {
		t.Errorf("display name = %q, want it kept", state.Config.DisplayNameFromDS)
	}
}
