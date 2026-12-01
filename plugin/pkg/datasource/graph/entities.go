package graph

import (
	"context"
	"errors"
	"fmt"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core/incidents"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

func (d *Views) graph(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	rels, err := d.Sources.Relationships(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	// Alert badges are extra: without Resource Graph access the graph is still shown, with a notice (none for a
	// source without alerts).
	alerts, alertsErr := d.Opt().Alerts(ctx, q.ModelID, "", dq.TimeRange.From, dq.TimeRange.To)
	if core.IsNotSupported(alertsErr) {
		alertsErr = nil
	}
	// A card's bell counts incidents, as the History view lists them, not the alerts Azure raised within them
	alerts = incidents.Rows(ctx, d.AppHTTP, d.Grafana, q.ModelID, alerts, dq.TimeRange.From, dq.TimeRange.To)
	// So is the achieved share of the health objective, read for the entities that have one.
	var withObjective []healthmodels.Entity
	for _, e := range entities {
		if e.Properties.HealthObjective != nil {
			withObjective = append(withObjective, e)
		}
	}
	gaps := d.ObjectiveGaps(ctx, q.ModelID, dq.TimeRange.From, dq.TimeRange.To)
	times, failed, err := d.StateTimes(ctx, q, withObjective, dq.TimeRange.From, dq.TimeRange.To, gaps)
	if err != nil {
		return nil, err
	}
	achieved := map[string]float64{}
	for name, st := range times {
		if a, ok := st.Achieved(); ok {
			achieved[name] = a
		}
	}
	// The effective resource type catalogs (the cards' resource types); without the settings, the shipped ones
	var typeNames resourcetypes.Set
	if d.App != nil {
		if settings, err := d.App.Get(ctx); err == nil {
			typeNames = settings.TypeSet()
		}
	}
	// What the cards show from the source: the nested models, and the resource types as names and icons (a health model's
	// is "nested model" instead)
	extras := map[string]nodeExtras{}
	hasChild := childSet(rels)
	root := healthmodels.RootEntity(entities, rels, healthmodels.ModelName(q.ModelID))
	pure := map[string]bool{}
	inMaintenance := d.MaintenanceUntil(ctx, q.ModelID, entities, rels)
	leftOut := core.LeftOut(gaps, withObjective, dq.TimeRange.From, dq.TimeRange.To)
	for _, e := range entities {
		x := nodeExtras{nested: d.Opt().NestedModel(q.ModelID, e), leftOut: int64(leftOut[e.Name].Seconds())}
		if end, ok := inMaintenance[e.Name]; ok {
			x.maintenance = end.UnixMilli()
		}
		if x.nested.ID == "" {
			if _, t := d.Opt().EntityResource(q.ModelID, e); t != "" {
				x.resourceType, x.typeIcon = core.TypeLook(e, t, typeNames)
			}
		}
		extras[e.Name] = x
		pure[e.Name] = pureNesting(e, x.nested, hasChild, root)
	}
	frames := graphFrames(healthmodels.ModelName(q.ModelID), entities, rels, alerts, achieved, extras)
	if q.ExpandNested != "" {
		// the nested models are read once for the expansion and the faces of the folded cards
		reads := newReads(d)
		d.expand(ctx, q, frames, typeNames, pure, reads)
		d.foldNested(ctx, frames, pure, typeNames, reads)
	}
	if q.Parents {
		appendParents(frames, d.parentsOf(ctx, q.ModelID), entities, rels)
	} else if q.Dependents && q.Entity != "" {
		appendParents(frames, d.dependentsOf(ctx, q.ModelID, q.Entity, entities, rels), entities, rels)
	}
	// The model the graph is of: the panel shows nothing of another model while the dashboard's model changes
	custom := map[string]any{"modelId": q.ModelID}
	meta := &data.FrameMeta{Custom: custom}
	// When the poll last read the model (a source with one), so the panel says how old the states are
	if at, ok := d.Opt().ReadAt(ctx, q.ModelID); ok {
		custom["readAt"] = at.UnixMilli()
	}
	if alertsErr != nil {
		meta.Notices = append(meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
			Text: "Alerts could not be read, so cards have no alert badges: " + alertsErr.Error()})
	}
	if len(failed) > 0 {
		meta.Notices = append(meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
			Text: fmt.Sprintf("History could not be read, so these cards have no achieved health objective: %v", failed)})
	}
	frames[0].Meta = meta
	return frames, nil
}

func (d *Views) dependencies(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	children, err := d.Children(ctx, q)
	if err != nil {
		return nil, err
	}
	return data.Frames{dependenciesFrame(children)}, nil
}

// resourceHealthEvents lists the Resource Health events of the entity's Azure resource in the time range;
// an entity without an Azure resource gets an empty table.
func (d *Views) resourceHealthEvents(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	var events []healthmodels.ResourceHealthEvent
	unsupported := false
	if g := e.Properties.SignalGroups.AzureResource; g != nil && g.AzureResourceID != "" {
		if !d.Opt().ResourceHealthCovers(q.ModelID, *e) {
			unsupported = true
		} else if events, err = d.Opt().ResourceHealthEvents(ctx, q.ModelID, g.AzureResourceID, dq.TimeRange.From, dq.TimeRange.To); errors.Is(err, healthmodels.ErrResourceHealthUnsupported) {
			unsupported, err = true, nil
		} else if err != nil {
			return nil, err
		}
	}
	f := resourceHealthFrame(events)
	if unsupported {
		// Not a failure: Resource Health doesn't cover this resource's type, and the view says so
		f.Meta = &data.FrameMeta{Custom: map[string]any{"unsupported": true},
			Notices: []data.Notice{{Severity: data.NoticeSeverityInfo, Text: healthmodels.ErrResourceHealthUnsupported.Error()}}}
	}
	return data.Frames{f}, nil
}

func (d *Views) entities(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	return data.Frames{entitiesFrame(entities)}, nil
}

func (d *Views) entity(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	// The resources' tenants, for the portal links; without them the links open in the default directory
	var ids []string
	g := e.Properties.SignalGroups
	if g.AzureResource != nil {
		ids = append(ids, g.AzureResource.AzureResourceID)
	}
	if g.AzureLogAnalytics != nil {
		ids = append(ids, g.AzureLogAnalytics.LogAnalyticsWorkspaceResourceID)
	}
	if g.AzureMonitorWorkspace != nil {
		ids = append(ids, g.AzureMonitorWorkspace.AzureMonitorWorkspaceResourceID)
	}
	tenants, err := d.Opt().ResourceTenants(ctx, q.ModelID, ids)
	if err != nil {
		log.DefaultLogger.Warn("Reading the resources' tenants failed", "error", err)
	}
	typeName, _ := d.TypeNameIcon(ctx, q.ModelID, *e)
	return data.Frames{entityFrame(e, tenants, typeName)}, nil
}

func (d *Views) signals(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	d.WithDefinitions(ctx, q.ModelID, e)
	nested := d.Opt().NestedModel(q.ModelID, *e)
	f := signalsFrame(e, nested.Name, d.Explore(ctx, q.ModelID, e, dq))
	if healthmodels.OnlyNests(*e) {
		d.appendFolded(ctx, f, nested, dq)
	}
	return data.Frames{f}, nil
}

// appendFolded adds to f the signals of what a card that the graph folds shows with the entity (an entity with nothing
// but what it nests: foldNested): the signals of the nested entity (the nested model's root without a reference), and
// again of what that nests in turn while it has nothing else, each with its entity's name. An entity that can't be
// read ends the chain.
func (d *Views) appendFolded(ctx context.Context, f *data.Frame, nested core.NestedRef, dq backend.DataQuery) {
	for range healthmodels.NestingDepthMax {
		target := d.Opt().NestedTarget(ctx, nested)
		if target == "" {
			return
		}
		e, err := d.Sources.Entity(ctx, nested.ID, target)
		if err != nil {
			return
		}
		d.WithDefinitions(ctx, nested.ID, e)
		next := d.Opt().NestedModel(nested.ID, *e)
		appendSignals(f, signalsFrame(e, next.Name, d.Explore(ctx, nested.ID, e, dq)), core.DisplayName(*e))
		if !healthmodels.OnlyNests(*e) {
			return
		}
		nested = next
	}
}
