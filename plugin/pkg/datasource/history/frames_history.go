package history

import (
	"cmp"
	"fmt"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// signalHistoryFrame returns the signal's points; signal (nil if not found) adds its unit and threshold lines, and
// explore a link to its query.
func signalHistoryFrame(q core.Query, signal *healthmodels.Signal, points []healthmodels.SignalPoint, stats healthmodels.Stats, bucket time.Duration, from time.Time, explore func(healthmodels.Signal) (link, unfiltered string)) *data.Frame {
	times := make([]time.Time, len(points))
	values := make([]*float64, len(points))
	states := make([]string, len(points))
	for i, p := range points {
		times[i], values[i], states[i] = p.OccurredAt, p.Value, p.HealthState
	}
	frame := data.NewFrame(q.Signal, data.NewField("Time", nil, times))
	if q.Format != core.FormatState {
		cfg := &data.FieldConfig{DisplayNameFromDS: q.Signal}
		if signal != nil {
			cfg.DisplayNameFromDS = cmp.Or(signal.DisplayName, signal.Name)
			cfg.Unit = healthmodels.GrafanaUnit(signal.DataUnit)
			cfg.Thresholds = core.SignalThresholds(signal)
			if explore != nil {
				if link, unfiltered := explore(*signal); link != "" {
					title := "Open the signal's query in Explore"
					if unfiltered != "" {
						title += " (without the dimension filter " + unfiltered + ")"
					}
					cfg.Links = []data.DataLink{{Title: title, URL: link, TargetBlank: true}}
				}
			}
		}
		frame.Fields = append(frame.Fields, data.NewField("Value", nil, values).SetConfig(cfg))
	}
	if q.Format != core.FormatValue {
		frame.Fields = append(frame.Fields, data.NewField("State", nil, states))
	}
	meta := &data.FrameMeta{Custom: map[string]any{
		"windows": stats.Windows, "cacheHits": stats.CacheHits, "pages": stats.Pages, "bucket": bucket.String(),
	}}
	if stats.Truncated {
		meta.Notices = append(meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
			Text: "Signal history was truncated: a window returned more pages than the per-window limit."})
	}
	if !stats.FirstPoint.IsZero() && stats.FirstPoint.Sub(from) > 2*time.Hour {
		meta.Notices = append(meta.Notices, data.Notice{Severity: data.NoticeSeverityInfo,
			Text: fmt.Sprintf("History starts at %s (the signal has no earlier data, or it is older than the source keeps).", stats.FirstPoint.Format(time.RFC3339))})
	}
	frame.Meta = meta
	return frame
}

// entityHistoryFrame is a step series: the state at `from`, each change, and the state at `to`.
func entityHistoryFrame(entity string, from, to time.Time, startState string, transitions []healthmodels.Transition, endState string) *data.Frame {
	times := []time.Time{from}
	states := []string{startState}
	for _, t := range transitions {
		times = append(times, t.OccurredAt)
		states = append(states, t.NewState)
	}
	times = append(times, to)
	states = append(states, endState)
	return data.NewFrame(entity,
		data.NewField("Time", nil, times),
		data.NewField("State", nil, states).SetConfig(&data.FieldConfig{DisplayNameFromDS: entity}),
	)
}

// signalStateFrame is a signal's health state over time (oldest first), labeled with the signal's display name.
func signalStateFrame(label string, points []healthmodels.SignalPoint) *data.Frame {
	times := make([]time.Time, len(points))
	states := make([]string, len(points))
	for i, p := range points {
		times[i], states[i] = p.OccurredAt, cmp.Or(p.HealthState, "Unknown")
	}
	return data.NewFrame(label,
		data.NewField("Time", nil, times),
		data.NewField("State", nil, states).SetConfig(&data.FieldConfig{DisplayNameFromDS: label}))
}

// signalValueFrame is a signal's states with its values, for the entity drawer's chart row: Value is hidden from
// Grafana's visualizations (the entity view's state timeline shows the states only), and meta.custom carries the
// signal's static rules (degraded, unhealthy: {operator, threshold}). Without any value it's signalStateFrame.
func signalValueFrame(label string, points []healthmodels.SignalPoint, s *healthmodels.Signal) *data.Frame {
	f := signalStateFrame(label, points)
	values := make([]*float64, len(points))
	hasValue := false
	for i, p := range points {
		values[i] = p.Value
		hasValue = hasValue || p.Value != nil
	}
	if !hasValue {
		return f
	}
	cfg := &data.FieldConfig{DisplayNameFromDS: label,
		Custom: map[string]any{"hideFrom": map[string]bool{"viz": true, "legend": true, "tooltip": true}}}
	if s != nil {
		cfg.Unit = healthmodels.GrafanaUnit(s.DataUnit)
	}
	f.Fields = append(f.Fields, data.NewField("Value", nil, values).SetConfig(cfg))
	rules := map[string]any{}
	if s != nil {
		for name, r := range map[string]*healthmodels.Rule{"degraded": s.EvaluationRules.DegradedRule, "unhealthy": s.EvaluationRules.UnhealthyRule} {
			if r != nil && r.Threshold != nil {
				rules[name] = map[string]any{"operator": r.Operator, "threshold": *r.Threshold}
			}
		}
	}
	f.Meta = &data.FrameMeta{Custom: map[string]any{"rules": rules}}
	return f
}

// stepFrame is a state series held until `end`, so its last state reaches the end of the row.
func stepFrame(label string, points []healthmodels.SignalPoint, end time.Time) *data.Frame {
	if n := len(points); n > 0 && points[n-1].OccurredAt.Before(end) {
		points = append(points[:n:n], healthmodels.SignalPoint{OccurredAt: end, HealthState: points[n-1].HealthState})
	}
	return signalStateFrame(label, points)
}

// signalTrendFrame is a signal's values over time, labeled name=<signal name> so it can be joined to the
// signals table, with the signal's unit and thresholds.
func signalTrendFrame(s *healthmodels.Signal, points []healthmodels.SignalPoint) *data.Frame {
	times := make([]time.Time, len(points))
	values := make([]*float64, len(points))
	for i, p := range points {
		times[i], values[i] = p.OccurredAt, p.Value
	}
	return data.NewFrame(s.Name,
		data.NewField("Time", nil, times),
		data.NewField("Value", data.Labels{"name": s.Name}, values).SetConfig(&data.FieldConfig{
			Unit: healthmodels.GrafanaUnit(s.DataUnit), Thresholds: core.SignalThresholds(s),
		}))
}
