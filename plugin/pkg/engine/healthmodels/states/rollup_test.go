package states

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func f(v float64) *float64 { return &v }

var no = false

func TestSignalState(t *testing.T) {
	deg := &healthmodels.Rule{Operator: "GreaterThan", Threshold: f(1)}
	unh := &healthmodels.Rule{Operator: "GreaterThan", Threshold: f(5)}
	for v, want := range map[float64]string{0.5: "Healthy", 1: "Healthy", 1.1: "Degraded", 5: "Degraded", 5.1: "Unhealthy"} {
		if got := SignalState(deg, unh, v); got != want {
			t.Errorf("SignalState(%v) = %s, want %s", v, got, want)
		}
	}
	low := &healthmodels.Rule{Operator: "LessThan", Threshold: f(90)}
	if SignalState(low, nil, 80) != "Degraded" || SignalState(nil, nil, 80) != "Healthy" {
		t.Error("LessThan or no rules")
	}
	for op, want := range map[string]bool{"GreaterThanOrEqual": true, "LessThanOrEqual": true, "Equal": true, "NotEqual": false, "Dynamic": false} {
		if got := RuleHolds(&healthmodels.Rule{Operator: op, Threshold: f(3)}, 3); got != want {
			t.Errorf("%s: %v", op, got)
		}
	}
}

func TestEntityState(t *testing.T) {
	std := func(s string) Child { return Child{State: s} }
	two := []Child{std("Healthy"), std("Unhealthy")}
	minH := &healthmodels.DependenciesRule{AggregationType: "MinHealthy", Unit: "Absolute", DegradedThreshold: f(2), UnhealthyThreshold: f(1)}
	cases := []struct {
		name    string
		signals []string
		kids    []Child
		rule    *healthmodels.DependenciesRule
		want    string
	}{
		{"nothing", nil, nil, nil, "Unknown"},
		{"signals only, worst", []string{"Healthy", "Degraded", "Unknown"}, nil, nil, "Degraded"},
		{"worst of children", nil, two, nil, "Unhealthy"},
		{"rule WorstOf", nil, two, &healthmodels.DependenciesRule{AggregationType: "WorstOf"}, "Unhealthy"},
		{"best of", nil, two, &healthmodels.DependenciesRule{AggregationType: "BestOf"}, "Healthy"},
		{"best of skips unknown", nil, []Child{std("Unknown"), std("Degraded")}, &healthmodels.DependenciesRule{AggregationType: "BestOf"}, "Degraded"},
		{"signals and children, worst", []string{"Degraded"}, two, nil, "Unhealthy"},
		{"limited unhealthy", nil, []Child{{"Unhealthy", "Limited"}}, nil, "Degraded"},
		{"limited degraded", nil, []Child{{"Degraded", "Limited"}}, nil, "Healthy"},
		{"suppressed", nil, []Child{{"Unhealthy", "Suppressed"}}, nil, "Unknown"},
		{"suppressed beside healthy", nil, []Child{{"Unhealthy", "Suppressed"}, std("Healthy")}, nil, "Healthy"},
		{"unknown children", nil, []Child{std("Unknown")}, nil, "Unknown"},
		{"min healthy: 2 of 3", nil, []Child{std("Healthy"), std("Healthy"), std("Unhealthy")}, minH, "Degraded"},
		{"min healthy: 1 of 3", nil, []Child{std("Healthy"), std("Degraded"), std("Unhealthy")}, minH, "Unhealthy"},
		{"min healthy: 3 of 3", nil, []Child{std("Healthy"), std("Healthy"), std("Healthy")}, minH, "Healthy"},
		{"min healthy percentage", nil, []Child{std("Healthy"), std("Unhealthy"), std("Unhealthy"), std("Unhealthy")},
			&healthmodels.DependenciesRule{AggregationType: "MinHealthy", Unit: "Percentage", DegradedThreshold: f(50), UnhealthyThreshold: f(20)}, "Degraded"},
		{"min healthy, no degraded threshold", nil, []Child{std("Unhealthy"), std("Healthy")},
			&healthmodels.DependenciesRule{AggregationType: "MinHealthy", Unit: "Absolute", UnhealthyThreshold: f(0)}, "Healthy"},
		{"max not healthy: 2", nil, []Child{std("Healthy"), std("Degraded"), std("Unhealthy")},
			&healthmodels.DependenciesRule{AggregationType: "MaxNotHealthy", Unit: "Absolute", DegradedThreshold: f(1), UnhealthyThreshold: f(2)}, "Unhealthy"},
		{"max not healthy: 1", nil, []Child{std("Healthy"), std("Healthy"), std("Unhealthy")},
			&healthmodels.DependenciesRule{AggregationType: "MaxNotHealthy", Unit: "Absolute", DegradedThreshold: f(1), UnhealthyThreshold: f(2)}, "Degraded"},
		{"max not healthy %, unknown counted", nil, []Child{std("Healthy"), std("Unknown")},
			&healthmodels.DependenciesRule{AggregationType: "MaxNotHealthy", Unit: "Percentage", UnhealthyThreshold: f(50), IgnoreUnknown: &no}, "Unhealthy"},
		{"max not healthy %, unknown ignored by default", nil, []Child{std("Healthy"), std("Unknown")},
			&healthmodels.DependenciesRule{AggregationType: "MaxNotHealthy", Unit: "Percentage", UnhealthyThreshold: f(50)}, "Healthy"},
	}
	for _, c := range cases {
		if got := EntityState(c.signals, c.kids, c.rule); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
