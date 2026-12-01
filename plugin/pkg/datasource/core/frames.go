package core

import (
	"cmp"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// StateColors are the health state colors used across the dashboards and the Health Graph panel.
var StateColors = map[string]string{
	"Healthy": "#73BF69", "Degraded": "#FFBF00", "Unhealthy": "#F2495C", "Unknown": "#8E8E8E",
}

func DisplayName(e healthmodels.Entity) string {
	return cmp.Or(e.Properties.DisplayName, e.Name)
}

// ShortResourceID shortens an Azure resource ID to "resource-group/name", as the portal shows it.
func ShortResourceID(id string) string {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	if len(parts) < 4 {
		return id
	}
	for i := 0; i+1 < len(parts); i++ {
		if strings.EqualFold(parts[i], "resourceGroups") {
			return parts[i+1] + "/" + parts[len(parts)-1]
		}
	}
	return parts[len(parts)-1]
}

func OptTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// OptString is s, or null when it's empty (a table cell's tooltip shows only for a value).
func OptString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func OptFloat(m map[string]float64, key string) *float64 {
	if v, ok := m[key]; ok {
		return &v
	}
	return nil
}

// FormatTags renders tags like the portal, "key : value", sorted by key.
func FormatTags(tags map[string]string) string {
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + " : " + tags[k]
	}
	return strings.Join(parts, ", ")
}

// TagsJSON is the tags as a JSON object, "" when there are none.
func TagsJSON(tags map[string]string) string {
	if len(tags) == 0 {
		return ""
	}
	b, _ := json.Marshal(tags)
	return string(b)
}

func OrEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func VariableFrame(text, value []string) *data.Frame {
	if text == nil {
		text, value = []string{}, []string{}
	}
	return data.NewFrame("options", data.NewField("text", nil, text), data.NewField("value", nil, value))
}

func EntityIcon(e healthmodels.Entity) string {
	if e.Properties.Icon == nil {
		return ""
	}
	return e.Properties.Icon.IconName
}

// SignalThresholds turns a signal's static evaluation rules into Grafana thresholds (health state colors),
// so charts show the degraded and unhealthy lines. Dynamic and equality rules have no fixed line: those
// signals get a single Healthy step, so Grafana's default thresholds (red at 80) don't apply.
func SignalThresholds(s *healthmodels.Signal) *data.ThresholdsConfig {
	type step struct {
		value float64
		color string
	}
	var steps []step
	below := false
	for _, rule := range []struct {
		r     *healthmodels.Rule
		color string
	}{{s.EvaluationRules.DegradedRule, StateColors["Degraded"]}, {s.EvaluationRules.UnhealthyRule, StateColors["Unhealthy"]}} {
		if rule.r == nil || rule.r.Threshold == nil {
			continue
		}
		switch rule.r.Operator {
		case "GreaterThan", "GreaterThanOrEqual":
			steps = append(steps, step{*rule.r.Threshold, rule.color})
		case "LessThan", "LessThanOrEqual":
			below = true
			steps = append(steps, step{*rule.r.Threshold, rule.color})
		}
	}
	if len(steps) == 0 {
		return &data.ThresholdsConfig{Mode: data.ThresholdsModeAbsolute,
			Steps: []data.Threshold{{Value: data.ConfFloat64(math.Inf(-1)), Color: StateColors["Healthy"]}}}
	}
	sort.Slice(steps, func(i, j int) bool { return steps[i].value < steps[j].value })
	cfg := &data.ThresholdsConfig{Mode: data.ThresholdsModeAbsolute}
	if !below {
		// Healthy below the lowest threshold; each threshold starts its state.
		cfg.Steps = append(cfg.Steps, data.Threshold{Value: data.ConfFloat64(math.Inf(-1)), Color: StateColors["Healthy"]})
		for _, st := range steps {
			cfg.Steps = append(cfg.Steps, data.Threshold{Value: data.ConfFloat64(st.value), Color: st.color})
		}
		return cfg
	}
	// "Less than" rules: the state applies below the threshold, so each color runs up to its threshold.
	cfg.Steps = append(cfg.Steps, data.Threshold{Value: data.ConfFloat64(math.Inf(-1)), Color: steps[0].color})
	for i, st := range steps {
		next := StateColors["Healthy"]
		if i+1 < len(steps) {
			next = steps[i+1].color
		}
		cfg.Steps = append(cfg.Steps, data.Threshold{Value: data.ConfFloat64(st.value), Color: next})
	}
	return cfg
}
