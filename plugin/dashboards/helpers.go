// Builders of the dashboard around the panels (annotations, variables, conditions), of queries and of field config.

package main

import (
	"fmt"

	"github.com/grafana/grafana-foundation-sdk/go/cog"
	dash "github.com/grafana/grafana-foundation-sdk/go/dashboardv2"
)

// --- Dashboard pieces ---

// annotationEntity is the entity whose notes, maintenance windows and incidents the dashboard shows as annotations
// (the Entity variable: All is every entity's).
func base(title, from, annotationEntity string) *dash.DashboardBuilder {
	// Read-only: the plugin owns them and rewrites them on updates; to change one, save a copy or use the library panels
	return dash.NewDashboardBuilder(title).Editable(false).
		Annotations([]cog.Builder[dash.AnnotationQueryKind]{
			// Grafana's built-in "Annotations & Alerts", as on every dashboard
			dash.NewAnnotationQueryBuilder().
				Name("Annotations & Alerts").BuiltIn(true).Enable(true).Hide(true).IconColor("rgba(0, 211, 255, 1)").
				LegacyOptions(map[string]any{"type": "dashboard"}).
				Query(grafanaQuery{}),
			// The health model's own notes on its entities (Azure data annotations; custom models: Grafana
			// annotations tagged azx-model and azx-entity), and its maintenance windows as bands
			dash.NewAnnotationQueryBuilder().
				Name("Health model annotations").Enable(true).Hide(true).IconColor("#B877D9").
				Query(q("annotations", "entity", annotationEntity)),
			// The incidents, from firing to ending
			dash.NewAnnotationQueryBuilder().
				Name("Incidents").Enable(true).Hide(true).IconColor("#F2495C").
				Query(q("incidentRegions", "entity", annotationEntity)),
		}).
		TimeSettings(dash.NewTimeSettingsBuilder().From(from).To("now").AutoRefresh("1m").AutoRefreshIntervals(refreshIntervals))
}

// refreshIntervals are the dashboards' auto-refresh choices.
var refreshIntervals = []string{"5s", "10s", "30s", "1m", "5m", "15m", "30m", "1h", "2h", "1d"}

// dsVariable picks the AzX Health Models datasource (Grafana starts on the default one of that type), so the
// dashboards work in any Grafana and with several datasources (connections: one per Azure identity): labeled Datasource,
// the tenant of a model is the model's own (the home page's Tenant filter), not the datasource's. The home page lists every
// datasource's models and its links carry var-ds.
func dsVariable(hide bool) *dash.DatasourceVariableBuilder {
	// In the dashboard's controls menu, not above the panels: with one datasource there is nothing to choose, and
	// with several it is there when needed
	v := dash.NewDatasourceVariableBuilder("ds").Label("Datasource").PluginId(dsType).Refresh(dash.VariableRefreshOnDashboardLoad).
		Hide(dash.VariableHideInControlsMenu)
	if hide {
		v = v.Hide(dash.VariableHideHideVariable)
	}
	return v
}

// viewAsVariable is whose default models the Health model list puts first: My teams or one team. It comes after Health
// model on the dashboard; the model list depends on it.
func viewAsVariable() *dash.QueryVariableBuilder {
	return variable("viewAs", "View as", "viewAsList", false)
}

func modelVariable() *dash.QueryVariableBuilder {
	return variable("model", "Health model", "modelList", false)
}

// variable is a query variable on our datasource. Multi-value ones (signals, dependencies) are hidden and
// select everything: panels repeat over them and conditional rendering checks whether they're empty.
func variable(name, label, queryType string, multi bool) *dash.QueryVariableBuilder {
	spec := map[string]any{"refId": queryType, "queryType": queryType, "datasource": map[string]any{"type": dsType, "uid": dsVar}}
	if queryType != "modelList" && queryType != "viewAsList" {
		spec["modelId"] = "${model}"
	}
	if queryType == "modelList" {
		// The default models of the teams View as names are listed first (the variable support reads it)
		spec["viewAs"] = "${viewAs}"
	}
	if multi {
		spec["entity"] = "${entity}"
	}
	if queryType == "entityList" {
		spec["modelId"] = "${model}"
		// The root is the model: All says it
		spec["excludeRoot"] = "true"
		// The nested models' entities are in the list too, as the graph shows them
		spec["expandNested"] = "all"
	}
	// Models come in the datasource's order (the main ones by name, then the nested ones, the default model first: the
	// variable starts on the first option), so Grafana mustn't re-sort them
	sort := dash.VariableSortAlphabeticalAsc
	if queryType == "modelList" || queryType == "viewAsList" {
		sort = dash.VariableSortDisabled
	}
	v := dash.NewQueryVariableBuilder(name).Label(label).Query(rawQuery(spec)).
		Refresh(dash.VariableRefreshOnDashboardLoad).Sort(sort).AllowCustomValue(true)
	if multi {
		all := "$__all"
		allText := "All"
		v = v.Multi(true).IncludeAll(true).Hide(dash.VariableHideHideVariable).
			Current(dash.VariableOption{Text: dash.StringOrArrayOfString{String: &allText}, Value: dash.StringOrArrayOfString{String: &all}})
	}
	return v
}

// ifValues shows a row or tab only while the variable has at least one value. Data conditions only work on
// single panels (auto grid items), not on rows or tabs, and plain grid items take no conditions.
func ifValues(variable string) *dash.ConditionalRenderingGroupBuilder {
	return variableCondition(variable, dash.ConditionalRenderingVariableSpecOperatorMatches, ".+")
}

// hasFeature shows a row or tab only while the model's source has the feature (a value of the features variable,
// from the modelFeatures query).
func hasFeature(name string) *dash.ConditionalRenderingGroupBuilder {
	return variableCondition("features", dash.ConditionalRenderingVariableSpecOperatorMatches, name)
}

// variableCondition shows a row or tab while the variable's value compares as given.
func variableCondition(variable string, op dash.ConditionalRenderingVariableSpecOperator, value string) *dash.ConditionalRenderingGroupBuilder {
	cond := dash.NewConditionalRenderingVariableBuilder().Variable(variable).Operator(op).Value(value)
	kind, err := cond.Build()
	group := dash.NewConditionalRenderingGroupBuilder().
		Visibility(dash.ConditionalRenderingGroupSpecVisibilityShow).Condition(dash.ConditionalRenderingGroupSpecConditionAnd)
	if err != nil {
		return group.RecordError("ifValues", err)
	}
	return group.Item(dash.ConditionalRenderingVariableKindOrConditionalRenderingDataKindOrConditionalRenderingTimeRangeSizeKind{
		ConditionalRenderingVariableKind: &kind,
	})
}

func key(id int) string { return fmt.Sprintf("panel-%d", id) }

func item(id int, x, y, w, h int64) *dash.GridItemBuilder {
	return dash.GridItem(key(id)).X(x).Y(y).Width(w).Height(h)
}

func transformation(id string, options map[string]any) *dash.TransformationBuilder {
	return dash.NewTransformationBuilder().Group(id).Options(options)
}

func queries(targets ...*dash.TargetBuilder) *dash.QueryGroupBuilder {
	g := dash.NewQueryGroupBuilder()
	for _, t := range targets {
		g = g.Target(t)
	}
	return g
}

func target(refID string, query cog.Builder[dash.DataQueryKind]) *dash.TargetBuilder {
	return dash.NewTargetBuilder().RefId(refID).Query(query)
}

// q is a query of our datasource on the dashboard's model: q("entity", "entity", "${entity}").
func q(queryType string, kv ...string) cog.Builder[dash.DataQueryKind] {
	spec := map[string]any{"queryType": queryType, "modelId": "${model}"}
	for i := 0; i+1 < len(kv); i += 2 {
		spec[kv[i]] = kv[i+1]
	}
	return rawQuery(spec)
}

// rawQuery is a DataQueryKind of our datasource with the given spec; the SDK has no types for it.
type rawQuery map[string]any

func (r rawQuery) Build() (dash.DataQueryKind, error) {
	uid := dsVar
	return dash.DataQueryKind{Kind: "DataQuery", Group: dsType, Version: "v0",
		Datasource: &dash.Dashboardv2DataQueryKindDatasource{Name: &uid}, Spec: map[string]any(r)}, nil
}

// grafanaQuery is the query of the built-in annotation, on the "-- Grafana --" datasource.
type grafanaQuery struct{}

func (grafanaQuery) Build() (dash.DataQueryKind, error) {
	name := "-- Grafana --"
	return dash.DataQueryKind{Kind: "DataQuery", Group: "grafana", Version: "v0",
		Datasource: &dash.Dashboardv2DataQueryKindDatasource{Name: &name}, Spec: map[string]any{}}, nil
}

// customViz is a panel plugin's VizConfig; the SDK has no types for our Health Graph panel.
func customViz(group string, options map[string]any) cog.Builder[dash.VizConfigKind] {
	return customVizBuilder{group, options}
}

type customVizBuilder struct {
	group   string
	options map[string]any
}

func (c customVizBuilder) Build() (dash.VizConfigKind, error) {
	return dash.VizConfigKind{Kind: "VizConfig", Group: c.group, Spec: dash.VizConfigSpec{Options: c.options,
		FieldConfig: dash.FieldConfigSource{Overrides: []dash.Dashboardv2FieldConfigSourceOverrides{}}}}, nil
}

// --- Field config helpers ---

func prop(id string, value any) dash.DynamicConfigValue {
	return dash.DynamicConfigValue{Id: id, Value: value}
}

func props(p ...dash.DynamicConfigValue) []dash.DynamicConfigValue { return p }

var (
	hidden    = prop("custom.hidden", true)
	colorText = cellOptions(map[string]any{"type": "color-text"})
	// Plain text color, so a color-text cell only colors mapped values
	textColor = prop("color", map[string]any{"mode": "fixed", "fixedColor": "text"})
)

func align(a string) dash.DynamicConfigValue       { return prop("custom.align", a) }
func width(px int) dash.DynamicConfigValue         { return prop("custom.width", px) }
func displayName(n string) dash.DynamicConfigValue { return prop("displayName", n) }
func cellOptions(o map[string]any) dash.DynamicConfigValue {
	return prop("custom.cellOptions", o)
}
func mappings(m []dash.ValueMapping) dash.DynamicConfigValue { return prop("mappings", m) }

func link(title, url string, newTab bool) dash.DynamicConfigValue {
	l := map[string]any{"title": title, "url": url}
	if newTab {
		l["targetBlank"] = true
	}
	return prop("links", []map[string]any{l})
}

// valueMap maps values to colors (and texts, when given), keeping their order.
func valueMap(colors [][2]string, text func(string) string) []dash.ValueMapping {
	// One mapping per value: the keys of one mapping's options are sorted by JSON, and Grafana lists legends in that order
	var out []dash.ValueMapping
	for i, c := range colors {
		color, index := c[1], int32(i)
		r := dash.ValueMappingResult{Color: &color, Index: &index}
		if text != nil {
			t := text(c[0])
			r.Text = &t
		}
		out = append(out, dash.ValueMapping{ValueMap: &dash.ValueMap{Type: dash.MappingTypeValue,
			Options: map[string]dash.ValueMappingResult{c[0]: r}}})
	}
	return out
}

// endingMap names how an incident ended, as the status badge does: the card closed for any reason but a paused rule is Closed.
func endingMap() []dash.ValueMapping {
	names := map[string]string{"recovered": "Recovered", "resolved": "Resolved manually", "paused": "Paused"}
	colors := [][2]string{{"recovered", "green"}, {"resolved", "purple"}, {"paused", "orange"}}
	for _, why := range []string{"closed", "removed", "off", "gone", "noalert", "aged"} {
		colors = append(colors, [2]string{why, "text"})
	}
	return valueMap(colors, func(v string) string {
		if n, ok := names[v]; ok {
			return n
		}
		return "Closed"
	})
}

func stateColors() [][2]string {
	out := make([][2]string, len(states))
	for i, s := range states {
		out[i] = [2]string{s.name, s.color}
	}
	return out
}

// stateMap colors health states; statusMap also shows them like the portal, "● Healthy".
func stateMap() []dash.ValueMapping { return valueMap(stateColors(), nil) }
func statusMap() []dash.ValueMapping {
	return valueMap(stateColors(), func(s string) string { return "● " + s })
}
