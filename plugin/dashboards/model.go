package main

import (
	"github.com/grafana/grafana-foundation-sdk/go/common"
	dash "github.com/grafana/grafana-foundation-sdk/go/dashboardv2"
	"github.com/grafana/grafana-foundation-sdk/go/timeseries"
)

// healthModel is the one dashboard: the model while Entity is All, one entity of it (under the model's context graph)
// when one is picked. Every panel is built by the helpers in main.go; this is the layout and the variables.
func healthModel() *dash.DashboardBuilder {
	e := "${entity}"

	// The graph is one panel in both states: Entity All shows the model, an entity focuses it (a panel that stays
	// mounted can move its view from one pick to the next)
	graph := modelGraphPanel(1)

	// Entity = All
	modelTimeline := timelinePanel(6, false)
	objectives := commitmentsPanel(5)
	dailyStatus := dailyStatusPanel(8)
	incidentsPerDay := incidentsPerDayPanel(10, "")
	incidents := alertsPanel(3, "")

	// One entity
	entity := entityPanel(12, e)

	return base("Health model", "now-7d", e).
		DatasourceVariable(dsVariable(true)).
		QueryVariable(modelVariable()).
		QueryVariable(viewAsVariable()).
		QueryVariable(entityVariable()).
		QueryVariable(variable("signal", "Signal", "signalList", true)).
		QueryVariable(variable("features", "Features", "modelFeatures", true)).
		Panel(key(1), graph).Panel(key(6), modelTimeline).Panel(key(5), objectives).Panel(key(8), dailyStatus).
		Panel(key(10), incidentsPerDay).Panel(key(3), incidents).
		Panel(key(12), entity).
		RowsLayout(dash.Rows().
			// 13 units is about 490 px: the whole graph fits the first screen of a 1512x808 window, tabs just below it
			Row(dash.Row("Graph").HideHeader(true).Collapse(false).
				GridLayout(dash.Grid().Item(item(1, 0, 0, 24, 18)))).
			// Titled (headers hidden) so the tabs have URL keys: Model-dtab=Incidents opens the incidents
			Row(dash.Row("Model").HideHeader(true).Collapse(false).ConditionalRendering(entityIs(true)).TabsLayout(dash.Tabs().
				Tab(dash.Tab("Timeline").GridLayout(dash.Grid().Item(item(6, 0, 0, 24, 16)))).
				Tab(dash.Tab("Commitments").GridLayout(dash.Grid().
					Item(item(8, 0, 0, 24, 7)).Item(item(5, 0, 7, 24, 7)))).
				Tab(dash.Tab("Incidents").GridLayout(dash.Grid().
					Item(item(10, 0, 0, 24, 8)).Item(item(3, 0, 8, 24, 10)))))).
			// The picked entity as one tile: its header, tabs and the picked tab (the panel's Entity view; the tab is
			// the address's entityTab, so no dashboard tabs). 13 units is about 490 px: the content scrolls inside.
			Row(dash.Row("Entity").HideHeader(true).Collapse(false).ConditionalRendering(entityIs(false)).
				GridLayout(dash.Grid().Item(item(12, 0, 0, 24, 13)))))
}

// entityIs shows a row or tab only while the Entity variable is All (all) or one entity (not all). Grafana compares
// a variable with Include All by "has the All value" when the condition's value is All.
func entityIs(all bool) *dash.ConditionalRenderingGroupBuilder {
	op := dash.ConditionalRenderingVariableSpecOperatorNotEquals
	if all {
		op = dash.ConditionalRenderingVariableSpecOperatorEquals
	}
	return variableCondition("entity", op, "All")
}

// modelGraphPanel is the dashboard's graph, untitled, with the nested models always opened (the graph query's
// expandNested, as the model page's Graph tab; the app's Nesting depth caps it); a card click picks the entity. With
// an entity picked it is the context graph: the whole graph with the picked entity, what it depends on and its path to
// the root at full strength, the view centered on it; All (the variable's "*") focuses nothing.
func modelGraphPanel(id int) *dash.PanelBuilder {
	options := map[string]any{"pickEntity": true, "fitMax": 1.5, "focusEntity": "${entity}"}
	return dash.NewPanelBuilder().Id(float64(id)).Title("").
		Data(queries(target("A", q("graph", "expandNested", "all")))).
		Visualization(customViz("azxmod-healthmodels-panel", options))
}

// incidentsPerDayPanel is the incidents of the range per day, stacked by severity.
func incidentsPerDayPanel(id int, e string) *dash.PanelBuilder {
	viz := timeseries.NewVisualizationV2Builder().
		DrawStyle(common.GraphDrawStyleBars).BarAlignment(common.BarAlignmentCenter).LineWidth(0).FillOpacity(85).
		Stacking(common.NewStackingConfigBuilder().Mode(common.StackingModeNormal).Group("A")).
		ShowPoints(common.VisibilityModeNever).AxisSoftMin(0).Decimals(0).
		Legend(common.NewVizLegendOptionsBuilder().ShowLegend(true).DisplayMode(common.LegendDisplayModeList).Placement(common.LegendPlacementBottom)).
		Tooltip(common.NewVizTooltipOptionsBuilder().Mode(common.TooltipDisplayModeMulti).Sort(common.SortOrderNone))
	for _, s := range []struct{ name, color string }{
		{"Sev0", "#F2495C"}, {"Sev1", "#FF7383"}, {"Sev2", "#FFBF00"}, {"Sev3", "#8AB8FF"}, {"Sev4", "#8E8E8E"},
	} {
		viz = viz.OverrideByName(s.name, props(prop("color", map[string]any{"mode": "fixed", "fixedColor": s.color})))
	}
	return dash.NewPanelBuilder().Id(float64(id)).Title("Incidents per day").
		Description("The incidents raised each day, stacked by severity.").
		Data(queries(target("A", q("incidentCounts", "entity", e)))).Visualization(viz)
}

// entityVariable holds the entity: All (the default; its value "*" is no entity to the datasource and the graph) shows
// the model. It is hidden, not in the row of pickers, and stays in the address (var-entity): a click on a card in the
// graph, the graph's search and the links to an entity set it, the header's × and the root card set it back to All.
func entityVariable() *dash.QueryVariableBuilder {
	all, allText := "$__all", "All"
	// Sorted as the datasource lists them: a nested model's entities follow their nesting entity
	return variable("entity", "Entity", "entityList", false).Sort(dash.VariableSortDisabled).IncludeAll(true).AllValue("*").
		Hide(dash.VariableHideHideVariable).
		Current(dash.VariableOption{Text: dash.StringOrArrayOfString{String: &allText}, Value: dash.StringOrArrayOfString{String: &all}})
}

// entityPanel is the picked entity as one tile (the panel's Entity view): the header, the tabs Timeline, Signals,
// Incidents, Data annotations and Resource Health and the picked tab's content. Its one query (the entity header)
// names the datasource and the model and carries the time range and Refresh to it; the tabs read their own queries.
func entityPanel(id int, e string) *dash.PanelBuilder {
	return dash.NewPanelBuilder().Id(float64(id)).Title("").
		Data(queries(target("A", q("entityHeader", "entity", e)))).
		Visualization(customViz("azxmod-healthmodels-panel", map[string]any{"view": "entity"}))
}
