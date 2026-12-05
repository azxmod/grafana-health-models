package alerts

import (
	"cmp"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// firedAlert is a fired Azure alert with the model that raised it.
type firedAlert struct {
	healthmodels.Alert
	Model healthmodels.Model
}

// firedAlertFrames is one frame per Azure alert that's currently fired, value 1, labeled with what the Teams
// message shows: model (name) and model_id, entity and commitment (the entity's display name), state
// (Degraded/Unhealthy), severity, description, azure_alert_url (the alert in the portal, to acknowledge it) and
// source (azure or grafana: who raised it, Alert.Source).
// An alert raised from health states (Alert.NoSourceLinks) has none of the azure_ labels about the alert; a custom
// model's (Alert.NoModelLink) has no azure_model_url either.
// Each Azure alert becomes its own Grafana alert, which resolves when the Azure alert does. No value is longer
// than healthmodels.MaxLabelRunes (the free text is cut): Grafana stores labels as annotation tags.
func firedAlertFrames(alerts []firedAlert) data.Frames {
	frames := data.Frames{}
	for _, a := range alerts {
		if a.Condition != "Fired" || a.ID == "" {
			continue
		}
		labels := data.Labels{
			"model": a.Model.Name, "model_id": a.Model.ID,
			"entity": a.EntityName, "commitment": cmp.Or(a.Entity, a.EntityName), "severity": a.Severity,
			"state": core.AlertState(a.SourceCreatedID), "description": a.Description, "azure_alert_url": core.PortalAlertURL(a.ID, a.TenantID),
			"azure_model_url": core.Portal(a.TenantID) + "resource" + a.Model.ID,
		}
		// When Azure raised it: Grafana's own start time restarts with Grafana. Stable per alert, so it can be a label.
		if !a.Fired.IsZero() {
			labels["fired"] = a.Fired.UTC().Format(time.RFC3339)
		}
		// Azure's own alert state (New, Acknowledged, Closed): acknowledging it in Azure changes the labels, so
		// Grafana notifies again and the card shows it
		labels["azure_state"] = a.State
		labels["azure_alert_id"] = a.ID // the card's Acknowledge button (resource acknowledge)
		// Which kind of source raised it, for the enriched alerts (the source's own flag, not guessed from the labels)
		labels["source"] = healthmodels.AlertFromAzure
		// An alert raised from health states (a custom model's, or an Azure model set to Grafana alerts) isn't an
		// Azure one: no portal link to it, no Acknowledge, no Azure state. A custom model has no portal page
		// either; an Azure model keeps its link.
		if a.NoSourceLinks {
			labels["source"] = cmp.Or(a.Source, healthmodels.AlertFromGrafana)
			for _, k := range []string{"azure_alert_url", "azure_state", "azure_alert_id"} {
				delete(labels, k)
			}
			if a.NoModelLink {
				delete(labels, "azure_model_url")
			}
		}
		for k, v := range labels {
			if v == "" {
				delete(labels, k)
			}
		}
		// Free text is cut to what Grafana's state history can store as a tag
		for _, k := range []string{"description", "commitment", "model"} {
			if v, ok := labels[k]; ok {
				labels[k] = healthmodels.ClampLabel(v)
			}
		}
		f := data.NewFrame("", data.NewField("Alert", labels, []float64{1}))
		f.Meta = &data.FrameMeta{Type: data.FrameTypeNumericMulti, TypeVersion: data.FrameTypeVersion{0, 1}}
		frames = append(frames, f)
	}
	return frames
}

func alertsFrame(modelID string, alerts []healthmodels.Alert) *data.Frame {
	models := make([]string, len(alerts))
	for i := range models {
		models[i] = modelID
	}
	return alertsFrameOf(models, alerts)
}

// alertsFrameOf is alertsFrame for rows of several models: models[i] is the model of alerts[i].
func alertsFrameOf(models []string, alerts []healthmodels.Alert) *data.Frame {
	f := data.NewFrame("alerts",
		data.NewField("Fired", nil, []time.Time{}), data.NewField("Entity", nil, []string{}),
		data.NewField("entityName", nil, []string{}), data.NewField("Severity", nil, []string{}),
		data.NewField("Condition", nil, []string{}), data.NewField("State", nil, []string{}),
		data.NewField("Resolved", nil, []*time.Time{}), data.NewField("Description", nil, []string{}),
		data.NewField("Alert", nil, []string{}), data.NewField("Incident", nil, []*int64{}),
		data.NewField("Ending", nil, []string{}),
		// when it fired in epoch milliseconds: the alert drawer's address (?alert=<model>|<entity>|<fired>) takes it
		data.NewField("firedMs", nil, []int64{}),
		// the model the rows are of: the nested model when the query was about a nested entity (the drawer's address too)
		data.NewField("modelId", nil, []string{}))
	for i, a := range alerts {
		modelID := models[i]
		// the incident's number; none (null) for an alert the plugin never posted
		var number *int64
		if a.Incident > 0 {
			number = &a.Incident
		}
		// An incident with no card of its own (the model's root has none) that is over recovered
		ending := a.Ending
		if ending == "" && a.Resolved != nil {
			ending = "recovered"
		}
		f.AppendRow(a.Fired, cmp.Or(a.Entity, a.EntityName), a.EntityName, a.Severity, a.Condition, a.State, a.Resolved, a.Description, a.Name, number, ending, a.Fired.UnixMilli(), modelID)
	}
	return f
}

// alertCountFrame is the one row of alertCount: Active, the alerts firing now, and Raised, those fired in [from, to].
func alertCountFrame(alerts []healthmodels.Alert, from, to time.Time) *data.Frame {
	var active, raised int64
	for _, a := range alerts {
		if isFiring(a) {
			active++
		}
		if !a.Fired.Before(from) && !a.Fired.After(to) {
			raised++
		}
	}
	return data.NewFrame("alertCount", data.NewField("Active", nil, []int64{active}), data.NewField("Raised", nil, []int64{raised}))
}

// commitmentsFrame lists commitments: Commitment, name (for links), State, Health objective, Achieved
// (% of the time range healthy, out of the time the state was known), Objective (Met, Missed, or "" when
// either is unknown), Degraded and Unhealthy (seconds in the time range), Active alerts, Raised alerts (the incidents of the
// time range, firing or resolved; alerts are incident rows, historyRows) and Left out (seconds of the
// time range that maintenance windows left out of the objective, custom models only).
func commitmentsFrame(entities []healthmodels.Entity, times map[string]states.StateTimes, alerts []healthmodels.Alert, leftOut map[string]time.Duration) *data.Frame {
	active, raised := map[string]int64{}, map[string]int64{}
	for _, a := range alerts {
		raised[a.EntityName]++
		if a.Condition == "Fired" {
			active[a.EntityName]++
		}
	}
	decimals := uint16(2)
	pct := &data.FieldConfig{Unit: "percent", Decimals: &decimals}
	f := data.NewFrame("commitments",
		data.NewField("Commitment", nil, []string{}), data.NewField("name", nil, []string{}),
		data.NewField("State", nil, []string{}),
		data.NewField("Health objective", nil, []*float64{}).SetConfig(pct),
		data.NewField("Achieved", nil, []*float64{}).SetConfig(pct),
		data.NewField("Objective", nil, []string{}),
		data.NewField("Degraded", nil, []*float64{}).SetConfig(&data.FieldConfig{Unit: "s"}),
		data.NewField("Unhealthy", nil, []*float64{}).SetConfig(&data.FieldConfig{Unit: "s"}),
		data.NewField("Active alerts", nil, []int64{}), data.NewField("Raised alerts", nil, []int64{}),
		data.NewField("Left out", nil, []int64{}).SetConfig(&data.FieldConfig{Unit: "s"}))
	for _, e := range entities {
		var achieved, degraded, unhealthy *float64
		if st, ok := times[e.Name]; ok {
			if a, ok := st.Achieved(); ok {
				achieved = &a
			}
			dg, uh := st["Degraded"].Seconds(), st["Unhealthy"].Seconds()
			degraded, unhealthy = &dg, &uh
		}
		met := objectiveOf(e, achieved)
		f.AppendRow(core.DisplayName(e), e.Name, cmp.Or(e.Properties.HealthState, "Unknown"), e.Properties.HealthObjective,
			achieved, met, degraded, unhealthy, active[e.Name], raised[e.Name], int64(leftOut[e.Name].Seconds()))
	}
	return f
}

// objectiveOf is "Met" or "Missed" for a commitment with a health objective and a known achieved share, else "".
func objectiveOf(e healthmodels.Entity, achieved *float64) string {
	obj := e.Properties.HealthObjective
	if obj == nil || achieved == nil {
		return ""
	}
	if *achieved < *obj {
		return "Missed"
	}
	return "Met"
}
