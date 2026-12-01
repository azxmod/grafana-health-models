package core

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"golang.org/x/sync/errgroup"
)

// Env is what every view reads through: the model sources and the app plugin's settings and maintenance windows.
// One Env serves a datasource instance; the views (graph, history, alerts, status) embed it.
type Env struct {
	// Sources is where the models come from (docs/contributing/design/custom-health-models.md), each read going to the source
	// that owns the model ID: Azure health models, then custom ones when their directory is set (custom.DirEnv).
	Sources healthmodels.Sources
	// AzureMonitor is the UID of Grafana's Azure Monitor datasource the signals link to (the datasource's setting
	// azureMonitorDatasource); none: the app plugin's setting of that name, saved before it moved, else no links.
	AzureMonitor string
	// App reads the app plugin's settings (appdata.SettingsReader); nil: the defaults.
	App SettingsGetter
	// Maintenance reads the app's maintenance windows (appdata.MaintenanceReader, maintenance.go); nil: none.
	Maintenance WindowsReader
	// Grafana is where this instance calls Grafana (its grafanaUrl setting).
	Grafana appdata.Endpoint
	// AppHTTP is the client for the app's resources (openCards).
	AppHTTP *http.Client
	// Routes says which models this datasource owns (firedAlerts with owned); nil: all it lists.
	Routes OwnerReader
	// References keeps which models reference which (the index of RefIndex); nil: worked out at each call.
	References *references.Cache
}

// RefIndex is which of the datasource's models reference which, from the snapshots and the custom files, never a live
// Azure read (references.Build): main and shared models, the models above a model.
func (d *Env) RefIndex(ctx context.Context) *references.Index {
	return d.References.Get(ctx, d.Sources, nil)
}

// RefIndexFrom is RefIndex for a handler that listed all of the datasource's sources already (ListModelsBySource): the
// index is built from that listing when it has to be built, not from a second one. A listing of fewer sources than the
// datasource has (ListModelsFrom of a subset) is not the index's to build from: the cache keeps it for every query.
func (d *Env) RefIndexFrom(ctx context.Context, models []healthmodels.Model, listings []healthmodels.Listing) *references.Index {
	if len(listings) != len(d.Sources) {
		return d.RefIndex(ctx)
	}
	return d.References.Get(ctx, d.Sources, &references.Listed{Models: models, Listings: listings})
}

// OwnerReader says which models the datasource owns (appdata.Routes).
type OwnerReader interface {
	Owns(ctx context.Context) (func(modelID string) bool, error)
}

// SettingsGetter reads the app plugin's settings.
type SettingsGetter interface {
	Get(ctx context.Context) (appdata.AppSettings, error)
}

// WindowsReader reads the app's maintenance windows of a model ("": every model's).
type WindowsReader interface {
	Windows(ctx context.Context, modelID string) ([]maintenance.Window, error)
}

// Handler answers one query type.
type Handler func(ctx context.Context, q Query, dq backend.DataQuery) (data.Frames, error)

// Opt is the sources' optional features.
func (d *Env) Opt() Optional { return Optional{d.Sources} }

// TypeIcon is the icon of the entity's resource type in the effective catalogs (the shipped rows with the app's
// changes on top; "" without one, for a hidden type, and for an entity that nests a model, which keeps the model's
// heart), for the cards and the timeline rows. Without the app's settings the shipped rows.
func (d *Env) TypeIcon(ctx context.Context, modelID string, e healthmodels.Entity) string {
	_, icon := d.TypeNameIcon(ctx, modelID, e)
	return icon
}

// TypeNameIcon is the name and icon of the entity's resource type (TypeIcon's rules; "", "" for an entity without a
// type or one that nests a model), from any source that has types.
func (d *Env) TypeNameIcon(ctx context.Context, modelID string, e healthmodels.Entity) (name, icon string) {
	if d.Opt().NestedModel(modelID, e).ID != "" {
		return "", ""
	}
	_, t := d.Opt().EntityResource(modelID, e)
	if t == "" {
		return "", ""
	}
	var set resourcetypes.Set
	if settings, err := d.Settings(ctx); err == nil {
		set = settings.TypeSet()
	}
	return TypeLook(e, t, set)
}

// TypeLook is the name and icon of the entity's resource type t in the set. An entity whose file names both a
// resourceType and an icon keeps its explicit icon: the type gives the name only (icon ""). An Azure entity's icon
// is the portal's kind, which the type's icon wins over. A custom entity is told by Properties.ResourceType != "":
// Azure's ARM entity has no such key today (if ARM adds one, revisit).
func TypeLook(e healthmodels.Entity, t string, set resourcetypes.Set) (name, icon string) {
	name, icon = resourcetypes.Lookup(t, set)
	if e.Properties.ResourceType != "" && e.Properties.Icon != nil {
		icon = ""
	}
	return name, icon
}

// Settings is the app's Settings (cached a minute); without a reader (an Env made without one) the defaults.
func (d *Env) Settings(ctx context.Context) (appdata.AppSettings, error) {
	if d.App == nil {
		return appdata.AppSettings{}, nil
	}
	return d.App.Get(ctx)
}

func Unhealthy(e healthmodels.Entity) bool {
	s := e.Properties.HealthState
	return s == "Degraded" || s == "Unhealthy"
}

// StateTimes reads the state history of each entity over [from, to] and adds up the time per state, leaving out the
// the gaps (ObjectiveGaps) left out.
// An entity whose history can't be read is left out and named in failed.
func (d *Env) StateTimes(ctx context.Context, q Query, entities []healthmodels.Entity, from, to time.Time, gaps map[string][]states.Interval) (map[string]states.StateTimes, []string, error) {
	if now := time.Now(); to.After(now) {
		to = now
	}
	out := map[string]states.StateTimes{}
	var mu sync.Mutex
	var failed []string
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for _, e := range entities {
		g.Go(func() error {
			start, transitions, _, err := d.Sources.EntityHistory(gctx, q.ModelID, e.Name, from, to)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if gctx.Err() != nil {
					return err
				}
				failed = append(failed, DisplayName(e))
				return nil
			}
			out[e.Name] = states.StateDurations(from, to, start, transitions, gaps[e.Name])
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, nil, err
	}
	sort.Strings(failed)
	return out, failed, nil
}

// Children returns the entity's child entities, sorted by display name.
func (d *Env) Children(ctx context.Context, q Query) ([]healthmodels.Entity, error) {
	rels, err := d.Sources.Relationships(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	isChild := map[string]bool{}
	for _, r := range rels {
		if r.Properties.ParentEntityName == q.Entity {
			isChild[r.Properties.ChildEntityName] = true
		}
	}
	if len(isChild) == 0 {
		return nil, nil
	}
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	var children []healthmodels.Entity
	for _, e := range entities {
		if isChild[e.Name] {
			children = append(children, e)
		}
	}
	sort.Slice(children, func(i, j int) bool { return DisplayName(children[i]) < DisplayName(children[j]) })
	return children, nil
}

// ListModels is every source's models for the lists that show what they can (modelList, modelStatus): a source
// that fails is logged and returned in failed, the others' models are kept. Only when nothing could be read is
// it an error.
func (d *Env) ListModels(ctx context.Context) (list []healthmodels.Model, failed []*healthmodels.SourceError, err error) {
	list, failed, _, err = d.ListModelsBySource(ctx)
	return list, failed, err
}

// ListModelsBySource is ListModels with how each source's listing went (healthmodels.Sources.Judged).
func (d *Env) ListModelsBySource(ctx context.Context) (list []healthmodels.Model, failed []*healthmodels.SourceError, listings []healthmodels.Listing, err error) {
	return d.ListModelsFrom(ctx, d.Sources)
}

// ListModelsFrom is ListModelsBySource over srcs (a subset of the datasource's sources, see Env.SourceNamed).
func (d *Env) ListModelsFrom(ctx context.Context, srcs healthmodels.Sources) (list []healthmodels.Model, failed []*healthmodels.SourceError, listings []healthmodels.Listing, err error) {
	list, listings, err = srcs.List(ctx)
	if err == nil {
		return list, nil, listings, nil
	}
	failed = healthmodels.SourceErrors(err)
	if len(failed) == len(srcs) {
		return nil, nil, nil, err
	}
	for _, f := range failed {
		log.DefaultLogger.Warn("Listing a source's health models failed", "source", f.Source, "error", f.Err)
	}
	return list, failed, listings, nil
}

// SourceNamed is the one source with the key (Sources.Key) as a Sources of its own; an error when there is none.
func (d *Env) SourceNamed(key string) (healthmodels.Sources, error) {
	for i, src := range d.Sources {
		if d.Sources.Key(i) == key {
			return healthmodels.Sources{src}, nil
		}
	}
	return nil, fmt.Errorf("no source %q", key)
}
