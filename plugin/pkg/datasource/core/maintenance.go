package core

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// Maintenance windows (docs/notifications/maintenance.md) are the app's: it keeps them and holds the notifications back
// (pkg/engine/notify). The datasource only reads them, through the app's maintenance resource as its service account,
// to show them: the graph's badge (graph), the band on the timelines (annotations) and the Health models page (modelStatus),
// and to leave their time out of a custom model's health objectives (ObjectiveGaps, LeftOut).
// Without the app's answer a view just has no windows.

// ModelWindows are the model's windows for a view; a failed read is logged as no windows (the view is still right
// without the extra).
func (d *Env) ModelWindows(ctx context.Context, modelID string) []maintenance.Window {
	if d.Maintenance == nil {
		return nil
	}
	list, err := d.Maintenance.Windows(ctx, modelID)
	if err != nil {
		log.DefaultLogger.Warn("Reading the maintenance windows failed", "error", err)
	}
	return list
}

// edgesOf are the relationships as the windows' scope reads them.
func edgesOf(rels []healthmodels.Relationship) []maintenance.Edge {
	edges := make([]maintenance.Edge, 0, len(rels))
	for _, r := range rels {
		edges = append(edges, maintenance.Edge{Parent: r.Properties.ParentEntityName, Child: r.Properties.ChildEntityName})
	}
	return edges
}

// MaintenanceNotes are the windows as notes on the entities they cover (an entity filters), one per entity and
// window with the window's end as TimeEnd, so the views draw a band.
func (d *Env) MaintenanceNotes(ctx context.Context, modelID, entity string, from, to time.Time) []healthmodels.Annotation {
	var windows []maintenance.Window
	for _, w := range d.ModelWindows(ctx, modelID) {
		if w.End.After(from) && w.Start.Before(to) {
			windows = append(windows, w)
		}
	}
	if len(windows) == 0 {
		return nil
	}
	entities, err := d.Sources.Entities(ctx, modelID)
	if err != nil {
		return nil
	}
	rels, err := d.Sources.Relationships(ctx, modelID)
	if err != nil {
		return nil
	}
	var all []string
	titles := map[string]string{}
	for _, e := range entities {
		all = append(all, e.Name)
		titles[e.Name] = DisplayName(e)
	}
	var notes []healthmodels.Annotation
	for _, w := range windows {
		covered := w.Entities(modelID, all, edgesOf(rels))
		text := w.Label()
		for _, name := range all {
			if covered[name] && (entity == "" || entity == name) {
				notes = append(notes, healthmodels.Annotation{Time: w.Start, TimeEnd: w.End, Entity: name, Title: titles[name], Text: text,
					Tags: map[string]string{"kind": "maintenance"}})
			}
		}
	}
	return notes
}

// MaintenanceUntil are the entities in an active window now, with the end of the one lasting longest.
func (d *Env) MaintenanceUntil(ctx context.Context, modelID string, entities []healthmodels.Entity, rels []healthmodels.Relationship) map[string]time.Time {
	now := time.Now()
	var all []string
	for _, e := range entities {
		all = append(all, e.Name)
	}
	until := map[string]time.Time{}
	for _, w := range d.ModelWindows(ctx, modelID) {
		if !w.Active(now) {
			continue
		}
		for name := range w.Entities(modelID, all, edgesOf(rels)) {
			if w.End.After(until[name]) {
				until[name] = w.End
			}
		}
	}
	return until
}

// ObjectiveGaps are, per entity, the stretches of [from, to] that maintenance windows cover, which the health
// objective leaves out; only for a model whose source computes its objectives (healthmodels.ObjectiveExcluder: custom
// models), else none. Past windows count as far as the app keeps them. A view reads them once and passes them to
// StateTimes and LeftOut.
func (d *Env) ObjectiveGaps(ctx context.Context, modelID string, from, to time.Time) map[string][]states.Interval {
	if !d.Opt().ExcludesMaintenance(modelID) {
		return nil
	}
	return d.MaintenanceIntervals(ctx, modelID, from, to)
}

// MaintenanceIntervals are, per entity, the stretches of [from, to] that maintenance windows cover, for any model
// (ObjectiveGaps is these for a model whose objectives leave them out).
func (d *Env) MaintenanceIntervals(ctx context.Context, modelID string, from, to time.Time) map[string][]states.Interval {
	var windows []maintenance.Window
	for _, w := range d.ModelWindows(ctx, modelID) {
		if w.End.After(from) && w.Start.Before(to) {
			windows = append(windows, w)
		}
	}
	if len(windows) == 0 {
		return nil
	}
	entities, err := d.Sources.Entities(ctx, modelID)
	if err != nil {
		return nil
	}
	rels, err := d.Sources.Relationships(ctx, modelID)
	if err != nil {
		return nil
	}
	var all []string
	for _, e := range entities {
		all = append(all, e.Name)
	}
	edges := edgesOf(rels)
	gaps := map[string][]states.Interval{}
	for _, w := range windows {
		for name := range w.Entities(modelID, all, edges) {
			gaps[name] = append(gaps[name], states.Interval{From: w.Start, To: w.End})
		}
	}
	return gaps
}

// LeftOut is, per entity of the list, how much of [from, to] (to capped at now, like StateTimes) its objective leaves out
// for maintenance, from the gaps ObjectiveGaps read.
func LeftOut(gaps map[string][]states.Interval, entities []healthmodels.Entity, from, to time.Time) map[string]time.Duration {
	if now := time.Now(); to.After(now) {
		to = now
	}
	out := map[string]time.Duration{}
	for _, e := range entities {
		if left := states.LeftOut(from, to, gaps[e.Name]); left > 0 {
			out[e.Name] = left
		}
	}
	return out
}
