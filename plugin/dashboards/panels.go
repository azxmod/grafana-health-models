// Panel builders: the panels of the Health model dashboard and of the library panels.

package main

import (
	"fmt"

	"github.com/grafana/grafana-foundation-sdk/go/common"
	dash "github.com/grafana/grafana-foundation-sdk/go/dashboardv2"
	"github.com/grafana/grafana-foundation-sdk/go/table"
)

// graphPanel is the library panel's health graph: a card opens the entity's drawer, the dashboard with the entity picked is
// its button.
func graphPanel(id int, library bool) *dash.PanelBuilder {
	options := map[string]any{
		"drawer":        true,
		"linkUrl":       fmt.Sprintf(entityURL, "${__entity}"),
		"nestedLinkUrl": nestedURL,
	}
	p := dash.NewPanelBuilder().Id(float64(id)).Title("")
	if library {
		p = p.Title("Health model")
	}
	return p.Data(queries(target("A", q("graph")))).
		Visualization(customViz("azxmod-healthmodels-panel", options))
}

// timelinePanel is every entity's state over time under its parents, collapsible (the portal's Timeline view), in
// the graph panel's timeline view. An entity's name opens its drawer like a card in the library panel, the entity on
// the dashboard otherwise, where the panel is untitled (its tab names it).
func timelinePanel(id int, library bool) *dash.PanelBuilder {
	p := dash.NewPanelBuilder().Id(float64(id)).Title("")
	if library {
		p = p.Title("Timeline")
	}
	return p.Data(queries(target("A", q("modelTimeline")))).
		Visualization(customViz("azxmod-healthmodels-panel", map[string]any{
			"view":          "timeline",
			"drawer":        library,
			"linkUrl":       fmt.Sprintf(entityURL, "${__entity}"),
			"nestedLinkUrl": nestedURL,
		}))
}

// commitmentsPanel is what the model's commitments did over the time range: objective, achieved, the result, how long
// degraded and unhealthy, incidents. Their state now is the drawer's and the graph's. Numbers are right-aligned and
// narrow, the commitment's name takes the rest.
func commitmentsPanel(id int) *dash.PanelBuilder {
	return dash.NewPanelBuilder().Id(float64(id)).Title("Objectives").
		Description("Entities with a health objective: what they achieved over the objective, red when below it. Achieved is the share of the time they were healthy, out of the time their state was known (a custom model leaves its maintenance windows out).").
		Data(queries(target("A", q("commitments")))).
		Visualization(customViz("azxmod-healthmodels-panel", map[string]any{"view": "objectives"}))
}

// dailyStatusPanel is the commitments' days: a row per commitment, a cell per day in the day's worst state
// (the graph panel's timeline view, Daily status, over the dailyStatus query) over the dashboard's time range.
// A library panel only.
func dailyStatusPanel(id int) *dash.PanelBuilder {
	return dash.NewPanelBuilder().Id(float64(id)).Title("Daily status").
		Data(queries(target("A", q("dailyStatus")))).
		Visualization(customViz("azxmod-healthmodels-panel", map[string]any{
			"view":          "timeline",
			"display":       "dailyStatus",
			"rows":          "commitments",
			"linkUrl":       fmt.Sprintf(entityURL, "${__entity}"),
			"nestedLinkUrl": nestedURL,
		}))
}


// alertsPanel lists the incidents of the model: a click on the Fired time opens the incident in the
// app's alert drawer; the entity column links to the entity on this dashboard.
func alertsPanel(id int, entityName string) *dash.PanelBuilder {
	severity := valueMap([][2]string{
		{"Sev0", "#F2495C"}, {"Sev1", "#FF7383"}, {"Sev2", "#FFBF00"}, {"Sev3", "#8AB8FF"}, {"Sev4", "#8E8E8E"},
		{"Fired", "#F2495C"}, {"Resolved", "#73BF69"},
	}, nil)
	viz := table.NewVisualizationV2Builder().CellHeight(common.TableCellHeightSm).
		Mappings(severity).NoValue("No incidents").
		// The incident's number as people say it; an empty cell, not the panel's noValue, for a row the app could not number
		OverrideByName("Incident", props(prop("unit", "prefix:#"), prop("noValue", " "), width(90))).
		OverrideByName("Severity", props(colorText, width(90))).
		OverrideByName("Fired", props(width(150), prop("unit", "time: D MMM HH:mm"), link("Open the incident", incidentURL, true))).
		OverrideByName("firedMs", props(hidden)).
		OverrideByName("modelId", props(hidden)).
		// Condition says again what Ending says; State is Azure's monitor state
		OverrideByName("Condition", props(hidden)).
		OverrideByName("State", props(hidden)).
		// The panel-wide noValue would also fill empty cells: an open incident isn't resolved
		OverrideByName("Resolved", props(prop("noValue", dash24), prop("unit", "time: D MMM HH:mm"), width(150))).
		// How the incident ended, as the Alerts page's status badge says it; empty while it is open
		OverrideByName("Ending", props(mappings(endingMap()), prop("noValue", dash24), colorText, width(150))).
		OverrideByName("Description", props(prop("noValue", dash24), prop("custom.wrapText", true))).
		OverrideByName("entityName", props(hidden)).
		OverrideByName("Alert", props(hidden))
	viz = viz.OverrideByName("Entity", props(link("Entity", fmt.Sprintf(entityURL, "${__data.fields.entityName}"), false), width(200)))
	return dash.NewPanelBuilder().Id(float64(id)).Title("Incidents").
		Description("The incidents in the dashboard time range, one row per incident with the worst severity it reached.").
		Data(queries(target("A", q("alerts", "entity", entityName)))).
		Visualization(viz)
}
