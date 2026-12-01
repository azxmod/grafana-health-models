package graph

import (
	"cmp"
	"fmt"
	"sort"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// graphFrames returns the Health Graph / Node Graph frames: nodes (id, title, state, subtitle, icon,
// alerts = incidents of the time range (incidents.Rows, as the History view counts them), activeAlerts = those not yet resolved, tags = JSON object,
// commitment = the entity is a commitment (healthmodels.IsCommitment),
// objective = health objective %, achieved = % of the time range healthy, for entities with an objective,
// issues = the entity's Degraded/Unhealthy signals, one "name: result (thresholds)" per line, issueState = the
// worst of their states, "" without issues, nestedModel = the ID of the health model the entity nests,
// nestedModelName its name and nestedEntity the entity of it that it references, "" for its root (the source's
// healthmodels.Nester); resourceType the entity's resource type as a name and typeIcon its catalog icon ("" when it has none), resourcetypes.Lookup;
// model the name of the nested model an entity of an expanded graph (ExpandNested) belongs to and modelId its ID, "" for the model asked for;
// description the entity's own description for its state (its alert configuration's), "";
// kind where the card comes from (KindOwn, KindNested, KindParent), parentKey the key of the card that opened the nested model it is in (for the models above, the key their cards share, KindParent) and name the entity's own name in its model ("" for a "+N more" card), so a client never reads them out of the id;
// sharedWith the key of the card whose nested model holds the full copy of the model this card nests, when it is nested in several places of an expanded graph (healthmodels.Expansion.Shared) and this card is left closed, "";
// folds the key the nested entity has in an expanded graph (EntityKey of this card's key and its name) when this card stands for it (the card's own key for a nested model's root): a nesting entity with nothing of its own is one card with what it nests (foldNested), which keeps the entity's id and title and takes the nested entity's icon, resource type and failing signals; shows the nested entity's title when it differs from title, "" otherwise (the card names itself by it, the title under it);
// sharedBy the keys of the closed cards that nest the same model as this card, one per line, on the card that holds the full copy (the counterpart of sharedWith), "";
// leftOut the seconds of the time range its objective leaves out for maintenance (custom models), maintenance the end (ms) of the maintenance window it is in now, 0 outside one) and edges
// (id, source, target). extras has the nested models and resource types by entity name.
func graphFrames(model string, entities []healthmodels.Entity, rels []healthmodels.Relationship, alerts []healthmodels.Alert, achieved map[string]float64, extras map[string]nodeExtras) data.Frames {
	fired, active := map[string]int64{}, map[string]int64{}
	for _, a := range alerts {
		fired[a.EntityName]++
		if a.Condition == "Fired" {
			active[a.EntityName]++
		}
	}
	nodes := data.NewFrame("nodes",
		data.NewField("id", nil, []string{}), data.NewField("title", nil, []string{}),
		data.NewField("state", nil, []string{}), data.NewField("subtitle", nil, []string{}),
		data.NewField("icon", nil, []string{}),
		data.NewField("alerts", nil, []int64{}), data.NewField("activeAlerts", nil, []int64{}),
		data.NewField("tags", nil, []string{}), data.NewField("commitment", nil, []bool{}),
		data.NewField("objective", nil, []*float64{}).SetConfig(&data.FieldConfig{Unit: "percent"}),
		data.NewField("achieved", nil, []*float64{}).SetConfig(&data.FieldConfig{Unit: "percent"}),
		data.NewField("issues", nil, []string{}), data.NewField("issueState", nil, []string{}),
		data.NewField("nestedModel", nil, []string{}), data.NewField("nestedModelName", nil, []string{}),
		data.NewField("nestedEntity", nil, []string{}), data.NewField("resourceType", nil, []string{}), data.NewField("typeIcon", nil, []string{}),
		data.NewField("maintenance", nil, []int64{}), data.NewField("leftOut", nil, []int64{}).SetConfig(&data.FieldConfig{Unit: "s"}),
		data.NewField("model", nil, []string{}), data.NewField("modelId", nil, []string{}), data.NewField("description", nil, []string{}),
		data.NewField("kind", nil, []string{}), data.NewField("parentKey", nil, []string{}), data.NewField("name", nil, []string{}),
		data.NewField("signalError", nil, []string{}), data.NewField("sharedWith", nil, []string{}),
		data.NewField("folds", nil, []string{}), data.NewField("shows", nil, []string{}), data.NewField("sharedBy", nil, []string{}))
	for _, e := range entities {
		x := extras[e.Name]
		issues, issueState := signalIssues(&e, x.nested.Name)
		nodes.AppendRow(e.Name, core.DisplayName(e), cmp.Or(e.Properties.HealthState, "Unknown"), e.Properties.Impact, core.EntityIcon(e),
			fired[e.Name], active[e.Name], core.TagsJSON(e.Properties.Tags), healthmodels.IsCommitment(e, model), e.Properties.HealthObjective, core.OptFloat(achieved, e.Name),
			strings.Join(issues, "\n"), issueState, x.nested.ID, x.nested.Name, x.nested.Entity, x.resourceType, x.typeIcon, x.maintenance, x.leftOut,
			"", "", entityDescription(e), KindOwn, "", e.Name, signalError(&e), "", "", "", "")
	}
	edges := data.NewFrame("edges",
		data.NewField("id", nil, []string{}), data.NewField("source", nil, []string{}), data.NewField("target", nil, []string{}))
	for _, r := range rels {
		edges.AppendRow(r.Name, r.Properties.ParentEntityName, r.Properties.ChildEntityName)
	}
	return data.Frames{nodes, edges}
}

// The kinds of a card in the nodes frame: an entity of the model itself, of a nested model opened below one of its
// nesting entities, or of a model above it (one that nests the model).
const (
	KindOwn    = "own"
	KindNested = "nested"
	KindParent = "parent"
)

// nodeExtras is what a graph card shows from the entity's source: the model it nests and its resource type's name.
type nodeExtras struct {
	nested       core.NestedRef
	resourceType string
	typeIcon     string
	// maintenance is when the maintenance window the entity is in ends, in milliseconds; 0: not in one
	maintenance int64
	// leftOut is the seconds of the time range that maintenance windows left out of the entity's objective
	leftOut int64
}

// signalError is the first error text among the entity's signals and its Resource Health, "" for none or when the
// entity's state is known: the reason an Unknown entity could not be evaluated, shown as a marker on its card. The
// sources say it as they have it.
func signalError(e *healthmodels.Entity) string {
	if st := e.Properties.HealthState; st != "" && st != "Unknown" {
		return ""
	}
	g := e.Properties.SignalGroups
	for _, s := range g.AllSignals() {
		if s.Status.Error != "" {
			return s.Status.Error
		}
	}
	if rh := g.ResourceHealthSignal(); rh != nil {
		return rh.Status.Error
	}
	return ""
}

// signalIssues lists the entity's signals that are Degraded or Unhealthy, worst first, as
// "name: result (degraded / unhealthy thresholds)", and returns the worst of their states. Unknown (no data)
// isn't an issue. Resource health counts when it's Degraded or Unhealthy.
func signalIssues(e *healthmodels.Entity, nestedModel string) ([]string, string) {
	type issue struct {
		state, text string
	}
	var found []issue
	g := e.Properties.SignalGroups
	for _, s := range g.AllSignals() {
		state := s.Status.HealthState
		if state != "Degraded" && state != "Unhealthy" {
			continue
		}
		result := "–"
		if s.Status.Value != nil {
			result = healthmodels.FormatValue(*s.Status.Value, s.DataUnit)
		}
		r := s.EvaluationRules
		name := cmp.Or(s.DisplayName, s.Name)
		// The signal that carries a nested model's state is the model, not its internal name (nestedhealthmodel-<id>): by
		// the model's name, or "Nested entity" when the sources can't say which
		if s.DisplayName == "" && strings.HasPrefix(strings.ToLower(s.Name), "nestedhealthmodel-") {
			name = "Nested entity"
			if shown, ok := healthmodels.NestedSignalName(s, nestedModel); ok {
				name = shown + " (nested entity)"
			}
		}
		found = append(found, issue{state, fmt.Sprintf("%s: %s (%s / %s)", name, result,
			healthmodels.FormatRule(r.DegradedRule, s.DataUnit), healthmodels.FormatRule(r.UnhealthyRule, s.DataUnit))})
	}
	if rh := g.ResourceHealthSignal(); rh != nil && (rh.Status.HealthState == "Degraded" || rh.Status.HealthState == "Unhealthy") {
		found = append(found, issue{rh.Status.HealthState, "Resource health: " + cmp.Or(rh.Status.AvailabilityState, rh.Status.HealthState)})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].state == "Unhealthy" && found[j].state != "Unhealthy" })
	var lines []string
	worst := ""
	for _, f := range found {
		lines = append(lines, f.text)
		if worst == "" || f.state == "Unhealthy" {
			worst = f.state
		}
	}
	return lines, worst
}
