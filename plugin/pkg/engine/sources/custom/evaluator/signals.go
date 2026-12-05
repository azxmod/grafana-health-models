package evaluator

import (
	"context"
	"encoding/json"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// definition is what makes a signal evaluate differently: its datasource, query, reducer, rules and interval.
func definition(s healthmodels.Signal) string {
	b, _ := json.Marshal([]any{s.Datasource, s.Query, s.Reducer, s.EvaluationRules, s.RefreshInterval})
	return string(b)
}

// runSignal queries and evaluates one signal. The range is the last 5 minutes, or twice the refresh interval when
// that is longer.
func (e *Evaluator) runSignal(ctx context.Context, s healthmodels.Signal) healthmodels.SignalStatus {
	now := e.now()
	st := healthmodels.SignalStatus{HealthState: "Unknown", ReportedAt: now}
	if s.Datasource == nil {
		st.Error = "the signal has no datasource"
		return st
	}
	window := max(5*time.Minute, 2*e.refreshOf(s))
	qctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	values, err := e.query(qctx, *s.Datasource, s.Query, now.Add(-window), now)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	v, ok := Reduce(s.Reducer, values)
	if !ok {
		st.Error = "the query returned no data"
		return st
	}
	st.Value = &v
	st.HealthState = states.SignalState(s.EvaluationRules.DegradedRule, s.EvaluationRules.UnhealthyRule, v)
	return st
}
