// Command dashboards writes the Health model dashboard as a v2 dashboard, built with the Grafana Foundation SDK, into
// the app's backend (plugin/pkg/features/install/dashboards), which installs it in Grafana: Grafana doesn't import v2
// dashboards listed in an app's plugin.json. It also writes the library panels the app installs (dashboards/library),
// from the same panel builders as the dashboard's. Run from the repo root: go -C plugin/dashboards run . [output dir]
//
// The dashboard has a ds variable (type azxmod-healthmodels-datasource; every query uses ${ds}), model (a modelList query)
// and entity (entityList, Include All, whose All value "*" the datasource reads as no entity); links pass
// ${ds:queryparam} and ${model:queryparam}; no model IDs hard-coded. Our queries and the graph panel have no SDK
// types, so rawQuery and customViz build them.
//
//   - The Health model dashboard (uid azxmod-healthmodels-model), the same page for the model and for one entity of it.
//     Entity All: the graph with the nested models opened (every level the Nesting depth allows), at a height (18 grid units, about 680 px) that fits a tall one on a laptop screen;
//     under it the Model tabs Timeline, Commitments (Daily status and the objectives) and Incidents
//     (per day by severity, and the incidents). One entity: its context graph, the entity header, the History tabs
//     Timeline (entityTimeline: the entity's state, a chart per signal, the dependencies), Signals, Incidents,
//     Data annotations and Resource Health (the last two only where the model's source has them: the hidden
//     features variable). Conditional rendering by the entity variable (equals / notEquals All); tabs and rows
//     are titled (hidden headers) so their URL keys are stable. Maintenance windows and incidents are annotation bands.
//   - The library panels (uids azxmod-healthmodels-graph, -timeline, -daily-status): the dashboard's
//     builders converted to v1 panel JSON by v1Panel, titled; their queries need the
//     dashboard's ds and model variables. The dashboard keeps its own panels, so an edit to a shared library
//     panel can't change it.
//   - State timelines color by value mappings (color.mode fixed), so the legend lists states. File provisioning logs a harmless "[SHOULD NOT HAPPEN] failed to
//     update managedFields" for v2 files.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/grafana/grafana-foundation-sdk/go/common"
	dash "github.com/grafana/grafana-foundation-sdk/go/dashboardv2"
	"github.com/grafana/grafana-foundation-sdk/go/statetimeline"
)

const (
	dsType = "azxmod-healthmodels-datasource"
	// Queries use the ds variable, so the dashboards work with any AzX Health Models datasource
	dsVar = "${ds}"

	modelUID = "azxmod-healthmodels-model"
	// Opens the dashboard with an entity picked, in the current model and time range; %s is the entity name.
	entityURL = "/d/azxmod-healthmodels-model/health-model?${ds:queryparam}&${model:queryparam}&var-entity=%s&${__url_time_range}"
	// Opens a nested model's overview; the graph panel fills in ${__model}.
	nestedURL = "/d/azxmod-healthmodels-model/health-model?${ds:queryparam}&var-model=${__model}&${__url_time_range}"
	// An incident in the app's alert drawer: model, entity and when it fired (epoch ms), from the alerts table's row (the model is the row's: a nested entity's incidents are its nested model's).
	incidentURL = "/a/azxmod-healthmodels-app/alerts?alert=${__data.fields.modelId:percentencode}|${__data.fields.entityName:percentencode}|${__data.fields.firedMs:raw}"

	dash24 = "–"
)

// Health state colors, the same in every panel and the Health Graph plugin.
var states = []struct{ name, color string }{
	{"Healthy", "#73BF69"}, {"Degraded", "#FFBF00"}, {"Unhealthy", "#F2495C"}, {"Unknown", "#8E8E8E"},
}

func stateColor(name string) string {
	for _, s := range states {
		if s.name == name {
			return s.color
		}
	}
	return ""
}

func main() {
	out := filepath.Join("..", "pkg", "features", "install", "dashboards")
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	for uid, builder := range map[string]*dash.DashboardBuilder{
		modelUID: healthModel(),
	} {
		file := uid + ".json"
		manifest, err := dash.Manifest(uid, builder).Build()
		if err != nil {
			fail(file, err)
		}
		b, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			fail(file, err)
		}
		if err := os.WriteFile(filepath.Join(out, file), append(b, '\n'), 0o644); err != nil {
			fail(file, err)
		}
		fmt.Println("wrote", filepath.Join(out, file))
	}
	for _, l := range libraryPanels() {
		file := filepath.Join(out, "library", l.UID+".json")
		b, err := l.marshal()
		if err != nil {
			fail(file, err)
		}
		if err := os.WriteFile(file, b, 0o644); err != nil {
			fail(file, err)
		}
		fmt.Println("wrote", file)
	}
}

func fail(file string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", file, err)
	os.Exit(1)
}

// --- Library panels: the overview's panels for people's own dashboards ---

// libraryPanel is one library panel the app installs: Grafana's library element (uid, name) with the panel's
// dashboard v1 model, which library panels are stored as.
type libraryPanel struct {
	UID   string
	Name  string
	panel *dash.PanelBuilder
}

// libraryPanels are the building blocks for people's own dashboards: the panels only this plugin draws (the graph,
// the timeline, the daily status), built like the overview's (the overview keeps its own panels: an edit to a shared
// library panel mustn't change the overview or the alert images). Tables are built from Grafana's table panel
// (docs/monitor/app-pages.md). Each description says what the panel shows, what a click does and which variables the dashboard
// needs.
func libraryPanels() []libraryPanel {
	return []libraryPanel{
		{UID: "azxmod-healthmodels-graph", Name: "Health model graph", panel: graphPanel(1, true).
			Description("The model's entities and how their health rolls up. A click opens the entity's details. Needs the variables ds and model.")},
		{UID: "azxmod-healthmodels-timeline", Name: "Health model timeline", panel: timelinePanel(1, true).
			Description("Every entity's health state over the time range, under its parents. A click opens the entity. Needs ds and model.")},
		{UID: "azxmod-healthmodels-daily-status", Name: "Health model daily status", panel: dailyStatusPanel(1).
			Description("Each commitment's worst state per day; a wrench marks maintenance days. A click opens the entity. Needs ds and model.")},
	}
}

// marshal is the file the app installs: {uid, name, model}.
func (l libraryPanel) marshal() ([]byte, error) {
	model, err := v1Panel(l.panel)
	if err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(map[string]any{"uid": l.UID, "name": l.Name, "model": model}, "", "  ")
	return append(b, '\n'), err
}

// v1Panel converts a v2 panel into the dashboard v1 panel JSON a library element holds (Grafana converts it when
// a v2 dashboard uses it): the datasource is ${ds} on the panel and each target.
func v1Panel(b *dash.PanelBuilder) (map[string]any, error) {
	kind, err := b.Build()
	if err != nil {
		return nil, err
	}
	p, ds := kind.Spec, map[string]any{"type": dsType, "uid": dsVar}
	targets := []map[string]any{}
	for _, pq := range p.Data.Spec.Queries {
		t := map[string]any{}
		if spec, ok := pq.Spec.Query.Spec.(map[string]any); ok {
			for k, v := range spec {
				t[k] = v
			}
		}
		t["refId"], t["datasource"] = pq.Spec.RefId, ds
		if pq.Spec.Hidden {
			t["hide"] = true
		}
		targets = append(targets, t)
	}
	transformations := []map[string]any{}
	for _, t := range p.Data.Spec.Transformations {
		transformations = append(transformations, map[string]any{"id": t.Group, "options": t.Spec.Options})
	}
	m := map[string]any{
		"type":            p.VizConfig.Group,
		"title":           p.Title,
		"datasource":      ds,
		"targets":         targets,
		"transformations": transformations,
		"options":         p.VizConfig.Spec.Options,
		"fieldConfig":     p.VizConfig.Spec.FieldConfig,
		"links":           p.Links,
	}
	if p.Description != nil {
		m["description"] = *p.Description
	}
	if o := p.Data.Spec.QueryOptions; o.MaxDataPoints != nil {
		m["maxDataPoints"] = *o.MaxDataPoints
	}
	if o := p.Data.Spec.QueryOptions; o.TimeFrom != nil {
		m["timeFrom"] = *o.TimeFrom
	}
	return m, nil
}

// stateTimeline colors health states by value mapping (color.mode fixed), so the legend lists the states.
func stateTimeline() *statetimeline.VisualizationV2Builder {
	return statetimeline.NewVisualizationV2Builder().
		ShowValue(common.VisibilityModeNever).MergeValues(true).RowHeight(0.8).DisablePagination().
		Legend(common.NewVizLegendOptionsBuilder().ShowLegend(true).DisplayMode(common.LegendDisplayModeList).Placement(common.LegendPlacementBottom)).
		Tooltip(common.NewVizTooltipOptionsBuilder().Mode(common.TooltipDisplayModeSingle).Sort(common.SortOrderNone)).
		ColorScheme(dash.NewFieldColorBuilder().Mode(dash.FieldColorModeIdFixed).FixedColor(stateColor("Unknown"))).
		Mappings(stateMap())
}
