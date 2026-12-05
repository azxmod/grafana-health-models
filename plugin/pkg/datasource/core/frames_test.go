package core

import (
	"fmt"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func TestSignalThresholds(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	steps := func(c *data.ThresholdsConfig) string {
		var out []string
		for _, s := range c.Steps {
			out = append(out, fmt.Sprintf("%v:%s", float64(s.Value), s.Color))
		}
		return strings.Join(out, " ")
	}
	var above healthmodels.Signal
	above.EvaluationRules.DegradedRule = &healthmodels.Rule{Operator: "GreaterThan", Threshold: ptr(60)}
	above.EvaluationRules.UnhealthyRule = &healthmodels.Rule{Operator: "GreaterThan", Threshold: ptr(85)}
	if got := steps(SignalThresholds(&above)); got != "-Inf:#73BF69 60:#FFBF00 85:#F2495C" {
		t.Errorf("greater-than steps = %s", got)
	}
	var below healthmodels.Signal
	below.EvaluationRules.DegradedRule = &healthmodels.Rule{Operator: "LessThan", Threshold: ptr(99)}
	below.EvaluationRules.UnhealthyRule = &healthmodels.Rule{Operator: "LessThan", Threshold: ptr(95)}
	if got := steps(SignalThresholds(&below)); got != "-Inf:#F2495C 95:#FFBF00 99:#73BF69" {
		t.Errorf("less-than steps = %s", got)
	}
	var dynamic healthmodels.Signal
	dynamic.EvaluationRules.UnhealthyRule = &healthmodels.Rule{Operator: "Dynamic"}
	if got := steps(SignalThresholds(&dynamic)); got != "-Inf:#73BF69" {
		t.Errorf("dynamic rule steps = %s, want only the healthy base", got)
	}
}
