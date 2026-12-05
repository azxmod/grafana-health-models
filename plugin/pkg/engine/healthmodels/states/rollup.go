package states

import "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"

// Evaluating a custom model (docs/contributing/design/custom-health-models.md): a signal's value against its rules, and an entity's state from
// its signals and its children, as Azure health models do it.

// RuleHolds says whether the value meets the rule (a static operator). A nil rule never holds.
func RuleHolds(r *healthmodels.Rule, v float64) bool {
	if r == nil || r.Threshold == nil {
		return false
	}
	t := *r.Threshold
	switch r.Operator {
	case "GreaterThan":
		return v > t
	case "GreaterThanOrEqual":
		return v >= t
	case "LessThan":
		return v < t
	case "LessThanOrEqual":
		return v <= t
	case "Equal":
		return v == t
	case "NotEqual":
		return v != t
	}
	return false
}

// SignalState is the state a value gives: Unhealthy when the unhealthy rule holds, else Degraded when the degraded
// rule holds, else Healthy.
func SignalState(degraded, unhealthy *healthmodels.Rule, v float64) string {
	switch {
	case RuleHolds(unhealthy, v):
		return "Unhealthy"
	case RuleHolds(degraded, v):
		return "Degraded"
	}
	return "Healthy"
}

// Child is a child entity as its parent sees it.
type Child struct {
	State  string
	Impact string // Standard (or ""), Limited, Suppressed
}

// Propagated is the state a child gives its parent after its impact: Limited turns Degraded into Healthy and
// Unhealthy into Degraded, Suppressed gives none (ok false).
func Propagated(c Child) (state string, ok bool) {
	switch c.Impact {
	case "Suppressed":
		return "", false
	case "Limited":
		switch c.State {
		case "Degraded":
			return "Healthy", true
		case "Unhealthy":
			return "Degraded", true
		}
	}
	return c.State, true
}

// WorstState is the worst of the states, Unknown ranking lowest: Unknown only when none is known (or there are
// none).
func WorstState(states ...string) string {
	worst := "Unknown"
	for _, s := range states {
		if stateSeverity(s) > stateSeverity(worst) {
			worst = s
		}
	}
	return worst
}

// BestState is the best known of the states; Unknown when none is known.
func BestState(states ...string) string {
	best := "Unknown"
	for _, s := range states {
		if sev := stateSeverity(s); sev > 0 && (best == "Unknown" || sev < stateSeverity(best)) {
			best = s
		}
	}
	return best
}

// EntityState is an entity's state: the worst of its signals' states and of its children rolled up by the rule
// (nil: worst-of). An entity with neither is Unknown.
func EntityState(signals []string, children []Child, rule *healthmodels.DependenciesRule) string {
	states := append([]string(nil), signals...)
	if dep, ok := rollUp(children, rule); ok {
		states = append(states, dep)
	}
	return WorstState(states...)
}

// rollUp is the state the children give by the rule; ok is false when none counts (no children, all Suppressed, or
// all Unknown with IgnoreUnknown).
func rollUp(children []Child, rule *healthmodels.DependenciesRule) (string, bool) {
	var states []string
	for _, c := range children {
		s, ok := Propagated(c)
		if !ok || (s == "Unknown" && rule != nil && rule.IgnoresUnknown()) {
			continue
		}
		states = append(states, s)
	}
	if len(states) == 0 {
		return "", false
	}
	if rule == nil {
		return WorstState(states...), true
	}
	switch rule.AggregationType {
	case "BestOf":
		return BestState(states...), true
	case "MinHealthy", "MaxNotHealthy":
		healthy := 0
		for _, s := range states {
			if s == "Healthy" {
				healthy++
			}
		}
		n := float64(healthy)
		if rule.AggregationType == "MaxNotHealthy" {
			n = float64(len(states) - healthy)
		}
		if rule.Unit == "Percentage" {
			n = n * 100 / float64(len(states))
		}
		reached := func(t *float64) bool {
			if t == nil {
				return false
			}
			if rule.AggregationType == "MinHealthy" {
				return n <= *t
			}
			return n >= *t
		}
		switch {
		case reached(rule.UnhealthyThreshold):
			return "Unhealthy", true
		case reached(rule.DegradedThreshold):
			return "Degraded", true
		}
		return "Healthy", true
	}
	return WorstState(states...), true
}
