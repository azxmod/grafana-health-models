package status

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"golang.org/x/sync/errgroup"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// modelStatus lists every visible model with its notification tags, counts of commitments and of entities with
// alerts (the entities that define alerts: healthmodels.HasAlerts), its state (the root entity's, which has the
// model's name) and its active alerts, for the app's home and settings pages (4 models at a time). A model whose
// entities can't be read gets an error instead of counts; so does a source whose models can't be listed (a row
// named after the source, no ID), unless no source can, and so does each definition a source couldn't load
// (healthmodels.DefinitionChecker: a row named after the file, its errors one per line). Active alerts that can't
// be read are a notice, not an error. With the query's Source, only that source is read (its models, alerts and
// invalid definitions). meta.custom says whether the app's settings were read (settingsRead).
func (d *Views) modelStatus(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	srcs := d.Sources
	if q.Source != "" {
		var err error
		if srcs, err = d.SourceNamed(q.Source); err != nil {
			return nil, err
		}
	}
	list, failed, listings, err := d.ListModelsFrom(ctx, srcs)
	if err != nil {
		return nil, err
	}
	rows := make([]modelStatusRow, len(list))
	azureNames := d.tenantNames(ctx, list)
	// The app's settings; unread, a model's alerts source is left out (""), not guessed
	settings, settingsErr := d.Settings(ctx)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	var active activeAlerts
	g.Go(func() error {
		active = d.activeAlerts(gctx, srcs)
		return nil
	})
	for i, m := range list {
		rows[i].model = m
		rows[i].tenantName = azureNames[m.ID]
		src, _ := d.Sources.For(m.ID)
		// Unread settings: notifications on
		rows[i].notifications = settingsErr != nil || settings.NotificationsOnFor(m.ID)
		// Who raises the model's alerts: a source that always alerts from states (custom models) is Grafana alerts; a
		// model that can choose follows the settings
		grafana := false
		rows[i].alertsChoice = healthmodels.HasAlertsChoice(src)
		if _, ok := src.(healthmodels.AlertsFromStates); ok {
			rows[i].alertsSource = healthmodels.AlertFromGrafana
		} else if healthmodels.HasAlertsChoice(src) && settingsErr == nil {
			rows[i].alertsSource = settings.AlertsSourceOf(m.ID)
			grafana = rows[i].alertsSource == healthmodels.AlertFromGrafana
			rows[i].fromStates = grafana
		}
		g.Go(func() error {
			entities, err := d.Sources.Entities(gctx, m.ID)
			if err != nil {
				rows[i].err = err.Error()
				return nil
			}
			rows[i].state = "Unknown"
			if at, ok := d.Opt().ReadAt(gctx, m.ID); ok {
				rows[i].readAt = at
			}
			for _, e := range entities {
				if e.Name == m.Name {
					rows[i].state = cmp.Or(e.Properties.HealthState, "Unknown")
				}
				commitment, alerts := healthmodels.IsCommitment(e, m.Name), healthmodels.HasAlerts(e)
				if grafana && healthmodels.AlertFor(e, e.Properties.HealthState) != nil {
					rows[i].stateAlerts++
				}
				for _, s := range e.Properties.SignalGroups.AllSignals() {
					rows[i].failing += btoi(s.Status.Error != "")
				}
				rows[i].commitments += btoi(commitment)
				rows[i].withAlerts += btoi(alerts)
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].err == "" {
			rows[i].activeAlerts = active.count(srcs, rows[i].model.ID)
			if rows[i].fromStates {
				// Azure's alerts aren't read for it, whatever that read says: its states are what alerts
				rows[i].activeAlerts = &rows[i].stateAlerts
			}
		}
	}
	// The maintenance windows active now, from the app
	if all := d.ModelWindows(ctx, ""); len(all) > 0 {
		now := time.Now()
		for i := range rows {
			for _, w := range all {
				if t, ok := w.TargetOf(rows[i].model.ID); ok && w.Active(now) {
					rows[i].windows++
					rows[i].windowModel = rows[i].windowModel || t.IsModel()
					if w.End.After(rows[i].windowEnd) {
						rows[i].windowEnd = w.End
					}
				}
			}
		}
	}
	// The index is of all the sources: the listing is the one this query made unless it was of one source only
	refs := d.RefIndex(ctx)
	if q.Source == "" {
		refs = d.RefIndexFrom(ctx, list, listings)
	}
	for i := range rows {
		rows[i].usedBy, rows[i].main = refs.Referrers(rows[i].model.ID), refs.Main(rows[i].model.ID)
	}
	for _, f := range failed {
		rows = append(rows, modelStatusRow{model: healthmodels.Model{Name: f.Source}, err: f.Err.Error()})
	}
	// Definitions a source couldn't load (a custom model file that doesn't validate): a row named after the file,
	// no ID, every error
	for _, src := range srcs {
		if c, ok := src.(healthmodels.DefinitionChecker); ok {
			for _, inv := range c.InvalidDefinitions(ctx) {
				rows = append(rows, modelStatusRow{model: healthmodels.Model{Name: inv.Name, Type: healthmodels.SourceType(src)},
					err: strings.Join(inv.Errors, "\n")})
			}
		}
	}
	f := modelStatusFrame(rows)
	f.Meta = &data.FrameMeta{}
	// settingsRead: the app's settings were read, so each row's Notifications is the model's
	custom := map[string]any{}
	f.Meta.Custom = custom
	// Whether a configured source lets its models choose their alerts source: the Configuration page's Azure Monitor section
	choice := false
	for _, src := range d.Sources {
		choice = choice || (healthmodels.HasAlertsChoice(src) && healthmodels.Configured(src))
	}
	custom["alertsChoice"] = choice
	custom["settingsRead"] = settingsErr == nil
	custom["referencesComplete"] = refs.Complete()
	if len(active.errs) > 0 {
		for _, err := range active.errs {
			f.Meta.Notices = append(f.Meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
				Text: "Active alerts could not be read: " + err})
		}
	}
	return data.Frames{f}, nil
}

// activeAlerts is what each source with alerts (healthmodels.AlertSource) has fired and not resolved, by its
// index in the datasource's Sources: counts by lower-case model ID, nil for a source without alerts or whose read
// failed (its error in errs).
type activeAlerts struct {
	bySource []map[string]int64
	errs     []string
}

// activeAlerts reads every source's fired alerts (back to its retention), one call per source (Azure: one Resource
// Graph query for every model).
func (d *Views) activeAlerts(ctx context.Context, srcs healthmodels.Sources) activeAlerts {
	now := time.Now()
	a := activeAlerts{bySource: make([]map[string]int64, len(srcs))}
	for i, src := range srcs {
		s, ok := src.(healthmodels.AlertSource)
		if !ok {
			continue
		}
		readCtx, cancel := core.LiveReadContext(ctx)
		alerts, err := s.FiredAlerts(readCtx, healthmodels.LookBack(src, now))
		cancel()
		if err != nil {
			log.DefaultLogger.Warn("Reading a source's active alerts failed", "source", healthmodels.SourceName(src), "error", err)
			a.errs = append(a.errs, healthmodels.SourceName(src)+": "+err.Error())
			continue
		}
		counts := map[string]int64{}
		for _, al := range alerts {
			counts[strings.ToLower(al.ModelID)]++
		}
		a.bySource[i] = counts
	}
	return a
}

// count is the model's active alerts from the source that owns it (the first, as Sources.For), nil when that
// source has no alerts or they couldn't be read.
func (a activeAlerts) count(srcs healthmodels.Sources, modelID string) *int64 {
	for i, src := range srcs {
		if !src.Owns(modelID) {
			continue
		}
		if i >= len(a.bySource) || a.bySource[i] == nil {
			return nil
		}
		n := a.bySource[i][strings.ToLower(modelID)]
		return &n
	}
	return nil
}

func btoi(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
