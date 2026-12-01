package graph

import (
	"cmp"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// entityFrame lists an entity's details like the portal's Entity details pane: Property and Value rows,
// with an Azure portal URL in link for the resource rows ("" otherwise).
// typeName is the entity's resource type as a name ("" without one), from any source.
// tenants is each resource's tenant by lower-cased ID (Service.ResourceTenants), for the links.
func entityFrame(e *healthmodels.Entity, tenants map[string]string, typeName string) *data.Frame {
	p := e.Properties
	f := data.NewFrame("entity",
		data.NewField("Property", nil, []string{}), data.NewField("Value", nil, []string{}),
		data.NewField("link", nil, []string{}), data.NewField("linkTitle", nil, []string{}))
	add := func(property, value, link string) {
		title := ""
		if link != "" {
			title = "Open in the Azure portal"
		}
		f.AppendRow(property, value, link, title)
	}
	add("Display name", core.DisplayName(*e), "")
	add("Health state", cmp.Or(p.HealthState, "Unknown"), "")
	if p.Impact == "Limited" || p.Impact == "Suppressed" {
		add("Impact", p.Impact, "") // Standard is the plain line and card: no row
	}
	rollUp := "WorstOf"
	if p.SignalGroups.Dependencies != nil && p.SignalGroups.Dependencies.AggregationType != "" {
		rollUp = p.SignalGroups.Dependencies.AggregationType
	}
	add("Dependencies configuration", cmp.Or(dependencyLabels[rollUp], rollUp), "")
	objective := "Not set"
	if p.HealthObjective != nil {
		objective = healthmodels.FormatValue(*p.HealthObjective, "Percent")
	}
	add("Health objective", objective, "")
	if typeName != "" {
		add("Resource type", typeName, "")
	}
	if g := p.SignalGroups.AzureResource; g != nil && g.AzureResourceID != "" {
		add("Azure resource", core.ShortResourceID(g.AzureResourceID), portalResourceURL(g.AzureResourceID, tenants))
	}
	if g := p.SignalGroups.AzureLogAnalytics; g != nil && g.LogAnalyticsWorkspaceResourceID != "" {
		add("Log Analytics workspace", core.ShortResourceID(g.LogAnalyticsWorkspaceResourceID), portalResourceURL(g.LogAnalyticsWorkspaceResourceID, tenants))
	}
	if g := p.SignalGroups.AzureMonitorWorkspace; g != nil && g.AzureMonitorWorkspaceResourceID != "" {
		add("Azure Monitor workspace", core.ShortResourceID(g.AzureMonitorWorkspaceResourceID), portalResourceURL(g.AzureMonitorWorkspaceResourceID, tenants))
	}
	if len(p.Tags) > 0 {
		add("Tags", core.FormatTags(p.Tags), "")
	}
	return f
}

// dependencyLabels names the child roll-up rules like the portal's "Dependencies configuration".
var dependencyLabels = map[string]string{
	"WorstOf": "Worst of", "BestOf": "Best of", "MinHealthy": "Min healthy", "MaxNotHealthy": "Max not healthy",
}

// portalResourceURL opens a resource in the Azure portal, in the resource's tenant when it's known.
func portalResourceURL(resourceID string, tenants map[string]string) string {
	return core.Portal(tenants[strings.ToLower(resourceID)]) + "resource" + resourceID
}

// signalsFrame lists an entity's signals with the portal's columns: Name, Type, Status, Thresholds (D/U), Result.
// A signal's error (what explains an Unknown state) is the "Error" column as the source gave it, beside "Last evaluated"
// (when the source last reported it); the Result is "–" without a value. "Info"
// and "Result info" (Markdown, null when there's nothing to say; healthmodels.SignalInfo and ResultInfo) are how
// the signal is evaluated and its latest result's error, time and context: the tables show them as the Name and
// Result cells' tooltips, like the portal's info icons.
// With explore (the Azure Monitor datasource is set), "Query" and "exploreUrl" link each signal to its query.
// nestedModel is the name of the model the entity nests, "" for none (healthmodels.NestedSignalName).
func signalsFrame(e *healthmodels.Entity, nestedModel string, explore func(healthmodels.Signal) (link, unfiltered string)) *data.Frame {
	f := data.NewFrame("signals",
		data.NewField("Name", nil, []string{}), data.NewField("name", nil, []string{}),
		data.NewField("Type", nil, []string{}), data.NewField("Status", nil, []string{}),
		data.NewField("Thresholds (D/U)", nil, []string{}), data.NewField("Result", nil, []string{}),
		data.NewField("Details", nil, []string{}), data.NewField("Last evaluated", nil, []*time.Time{}),
		data.NewField("Info", nil, []*string{}), data.NewField("Result info", nil, []*string{}),
		data.NewField("Error", nil, []string{}), data.NewField("Entity", nil, []string{}))
	g := e.Properties.SignalGroups
	for _, s := range g.AllSignals() {
		result := "–"
		if s.Status.Value != nil {
			result = healthmodels.FormatValue(*s.Status.Value, s.DataUnit)
		}
		r := s.EvaluationRules
		label, kind := cmp.Or(s.DisplayName, s.Name), healthmodels.SignalKindLabel(s.SignalKind)
		if name, ok := healthmodels.NestedSignalName(s, nestedModel); ok {
			label, kind = name, "Nested entity"
		}
		f.AppendRow(label, s.Name, kind,
			cmp.Or(s.Status.HealthState, "Unknown"),
			healthmodels.FormatRule(r.DegradedRule, s.DataUnit)+" / "+healthmodels.FormatRule(r.UnhealthyRule, s.DataUnit),
			result, cmp.Or(s.Status.Error, s.Status.AdditionalContext), core.OptTime(s.Status.ReportedAt), core.OptString(healthmodels.SignalInfo(s)),
			core.OptString(healthmodels.ResultInfo(s.Status.Error, s.Status.AdditionalContext, s.Status.ReportedAt)), s.Status.Error, "")
	}
	if rh := g.ResourceHealthSignal(); rh != nil {
		f.AppendRow("Resource health", rh.SignalName, healthmodels.SignalKindLabel("AzureResourceHealth"),
			cmp.Or(rh.Status.HealthState, "Unknown"), "–", cmp.Or(rh.Status.AvailabilityState, "–"),
			cmp.Or(rh.Status.Error, rh.Status.Summary), core.OptTime(rh.Status.ReportedAt), (*string)(nil),
			core.OptString(healthmodels.ResultInfo(rh.Status.Error, rh.Status.Summary, rh.Status.ReportedAt)), rh.Status.Error, "")
	}
	if explore != nil {
		cells, links := make([]string, f.Rows()), make([]string, f.Rows())
		for i, s := range g.AllSignals() {
			if link, unfiltered := explore(s); link != "" {
				cells[i], links[i] = core.ExploreTitle(unfiltered), link
			}
		}
		f.Fields = append(f.Fields, data.NewField("Query", nil, cells), data.NewField("exploreUrl", nil, links))
	}
	return f
}

// appendSignals adds the signals of src (another entity's signalsFrame) to dst, each with the entity's name in the
// Entity column, without src's row for the model it nests (the next entity of the chain is that one). A column dst has
// and src lacks is left empty.
func appendSignals(dst, src *data.Frame, entity string) {
	typ, _ := src.FieldByName("Type")
	for i := 0; i < src.Rows(); i++ {
		if typ.At(i) == "Nested entity" {
			continue
		}
		for _, f := range dst.Fields {
			if f.Name == "Entity" {
				f.Append(entity)
			} else if sf, _ := src.FieldByName(f.Name); sf != nil {
				f.Append(sf.At(i))
			} else {
				f.Append("")
			}
		}
	}
}

// dependenciesFrame lists child entities like the portal's Dependencies tab: Name, Type, Status, plus
// the entity name (name) for links.
func dependenciesFrame(children []healthmodels.Entity) *data.Frame {
	f := data.NewFrame("dependencies",
		data.NewField("Name", nil, []string{}), data.NewField("name", nil, []string{}),
		data.NewField("Type", nil, []string{}), data.NewField("Status", nil, []string{}))
	for _, c := range children {
		f.AppendRow(core.DisplayName(c), c.Name, "Dependency", cmp.Or(c.Properties.HealthState, "Unknown"))
	}
	return f
}

func entitiesFrame(entities []healthmodels.Entity) *data.Frame {
	f := data.NewFrame("entities",
		data.NewField("id", nil, []string{}), data.NewField("Entity", nil, []string{}),
		data.NewField("State", nil, []string{}), data.NewField("Impact", nil, []string{}),
		data.NewField("Signals", nil, []int64{}), data.NewField("Health objective", nil, []*float64{}))
	for _, e := range entities {
		p := e.Properties
		f.AppendRow(e.Name, core.DisplayName(e), cmp.Or(p.HealthState, "Unknown"), p.Impact,
			int64(len(p.SignalGroups.AllSignals())), p.HealthObjective)
	}
	return f
}

// resourceHealthFrame lists Resource Health events (newest first): Time, State (the availability state,
// empty for events without one), Title, Reason ("Unplanned, Transient"), Cause and Summary.
func resourceHealthFrame(events []healthmodels.ResourceHealthEvent) *data.Frame {
	f := data.NewFrame("resourceHealth",
		data.NewField("Time", nil, []time.Time{}), data.NewField("State", nil, []string{}),
		data.NewField("Title", nil, []string{}), data.NewField("Reason", nil, []string{}),
		data.NewField("Cause", nil, []string{}), data.NewField("Summary", nil, []string{}))
	for _, e := range events {
		p := e.Properties
		var reason []string
		for _, r := range []string{p.ReasonType, p.ReasonChronicity} {
			if r != "" {
				reason = append(reason, r)
			}
		}
		f.AppendRow(p.OccurredTime, p.AvailabilityState, p.Title, strings.Join(reason, ", "), p.HealthEventCause, p.Summary)
	}
	return f
}
