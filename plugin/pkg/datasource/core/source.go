package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Optional calls the features only some sources have (healthmodels.AlertSource and the rest), on the source that
// owns the model (or alert) ID; the calls that aren't about one model ask every source. A source without the
// feature returns errNotSupported, which the handlers treat like any other read error.
type Optional struct{ Sources healthmodels.Sources }

// LiveReadTimeout is how long a page waits for a read that stays live (the alerts, Resource Health, the resources'
// tenants: the source's own service, not the poll's snapshot). A source that can't be reached retries its sign-in for
// half a minute; the page answers without it after this, and says it could not read it. Azure's Resource Graph
// answers in 0.2 to 0.6 s when idle and was measured at 2 to 5 s while the poll's round reads every model: 10 s is
// twice the worst of those, and a read that still runs out answers with the last read where the
// source has one (azurehm's alerts).
const LiveReadTimeout = 10 * time.Second

// RuleReadTimeout is how long an alert rule's read waits (healthmodels.AsRuleRead): nobody is waiting at a page, and a
// rule that gives up too soon raises its error alert for a slow Azure.
const RuleReadTimeout = 30 * time.Second

var pageReadTimeout = LiveReadTimeout

// SetPageReadTimeout changes the limit of a page's live reads and returns what puts it back: for tests, which don't
// wait the real seconds.
func SetPageReadTimeout(d time.Duration) (restore func()) {
	old := pageReadTimeout
	pageReadTimeout = d
	return func() { pageReadTimeout = old }
}

// LiveReadContext is ctx limited to LiveReadTimeout, or to RuleReadTimeout for an alert rule's read.
func LiveReadContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if healthmodels.IsRuleRead(ctx) {
		return context.WithTimeout(ctx, RuleReadTimeout)
	}
	return context.WithTimeout(ctx, pageReadTimeout)
}

// unsupportedError is a feature the source doesn't have (errNotSupported).
type unsupportedError struct{ feature string }

func (e unsupportedError) Error() string { return "this health model source has no " + e.feature }

func ErrNotSupported(feature string) error { return unsupportedError{feature} }

// IsNotSupported says whether err is errNotSupported's: the views leave out what a source doesn't have (custom
// models' alerts) instead of showing an error.
func IsNotSupported(err error) bool {
	var u unsupportedError
	return errors.As(err, &u)
}

// feature is the source that find (Sources.For or ForAlert) gives for id, as a T, or the error to return: no
// source, or errNotSupported.
func feature[T any](find func(string) (healthmodels.Source, error), id, name string) (T, error) {
	var zero T
	src, err := find(id)
	if err != nil {
		return zero, err
	}
	f, ok := src.(T)
	if !ok {
		return zero, ErrNotSupported(name)
	}
	return f, nil
}

// HasSignalQueries is whether the model's source says which datasource and query chart a signal
// (healthmodels.SignalQuerier).
func (o Optional) HasSignalQueries(modelID string) bool {
	_, err := feature[healthmodels.SignalQuerier](o.Sources.For, modelID, "signal queries")
	return err == nil
}

// HasResourceHealth is whether the model's source has Resource Health events (healthmodels.ResourceHealthSource).
func (o Optional) HasResourceHealth(modelID string) bool {
	_, err := feature[healthmodels.ResourceHealthSource](o.Sources.For, modelID, "Resource Health")
	return err == nil
}

// ResourceHealthCovers is whether Resource Health can have events for the entity: the source says so per entity
// (healthmodels.ResourceHealthCoverage), else every entity of a source that has Resource Health is covered.
func (o Optional) ResourceHealthCovers(modelID string, e healthmodels.Entity) bool {
	r, err := feature[healthmodels.ResourceHealthSource](o.Sources.For, modelID, "Resource Health")
	if err != nil {
		return false
	}
	if c, ok := r.(healthmodels.ResourceHealthCoverage); ok {
		return c.ResourceHealthCovers(e)
	}
	return true
}

// HasResources is whether the model's entities can be resources of a platform with portal links and workspaces:
// Azure's, which also has Resource Health (healthmodels.ResourceHealthSource). A custom model's entities have a
// resource type and never a resource.
func (o Optional) HasResources(modelID string) bool {
	return o.HasResourceHealth(modelID)
}

// HasAnnotations is whether the model's source keeps notes on its entities (healthmodels.Annotator): Azure's data
// annotations, Grafana annotations on custom models.
func (o Optional) HasAnnotations(modelID string) bool {
	_, err := feature[healthmodels.Annotator](o.Sources.For, modelID, "annotations")
	return err == nil
}

// ExcludesMaintenance is whether the model's source computes its objectives itself, so that maintenance windows leave
// their time out of them (healthmodels.ObjectiveExcluder).
func (o Optional) ExcludesMaintenance(modelID string) bool {
	_, err := feature[healthmodels.ObjectiveExcluder](o.Sources.For, modelID, "objectives that leave maintenance out")
	return err == nil
}

func (o Optional) Alerts(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Alert, error) {
	a, err := feature[healthmodels.AlertSource](o.Sources.For, modelID, "alerts")
	if err != nil {
		return nil, err
	}
	ctx, cancel := LiveReadContext(ctx)
	defer cancel()
	return a.Alerts(ctx, modelID, entityName, from, to)
}

// FiredAlerts is every source's fired alerts back to its retention (at now), newest first. A source that isn't ready yet (healthmodels.ErrNotReady)
// is skipped while it is within its grace period (tr; skipped counts them, and the caller holds the answer back) and is an error after it, like
// any other source's error, which fails the read. Without tr a source that isn't ready fails it at once.
func (o Optional) FiredAlerts(ctx context.Context, now time.Time, tr *NotReadyTracker) (all []healthmodels.Alert, skipped int, err error) {
	found := false
	for _, src := range o.Sources {
		a, ok := src.(healthmodels.AlertSource)
		if !ok {
			continue
		}
		found = true
		name := healthmodels.SourceName(src)
		readCtx, cancel := LiveReadContext(ctx)
		alerts, err := a.FiredAlerts(readCtx, healthmodels.LookBack(src, now))
		cancel()
		switch {
		case errors.Is(err, healthmodels.ErrNotReady) && tr != nil:
			if !tr.Waiting(name) {
				return nil, 0, fmt.Errorf("%s: still not ready after %s: %s", name, tr.grace, err)
			}
			skipped++
			continue
		case err != nil:
			return nil, 0, err
		}
		if tr != nil {
			tr.Ready(name)
		}
		all = append(all, alerts...)
	}
	if !found {
		return nil, 0, ErrNotSupported("alerts")
	}
	if len(o.Sources) > 1 {
		sort.SliceStable(all, func(i, j int) bool { return all[i].Fired.After(all[j].Fired) })
	}
	return all, skipped, nil
}

func (o Optional) AlertByID(ctx context.Context, id string) (healthmodels.AlertDetails, error) {
	a, err := feature[healthmodels.Acknowledger](o.Sources.ForAlert, id, "acknowledging")
	if err != nil {
		return healthmodels.AlertDetails{}, err
	}
	return a.AlertByID(ctx, id)
}

func (o Optional) Acknowledge(ctx context.Context, id string, visible []healthmodels.Model) (healthmodels.AlertDetails, error) {
	a, err := feature[healthmodels.Acknowledger](o.Sources.ForAlert, id, "acknowledging")
	if err != nil {
		return healthmodels.AlertDetails{}, err
	}
	return a.Acknowledge(ctx, id, visible)
}

// ResourceHealthEvents: the events of a resource of one of modelID's entities, from that model's source.
func (o Optional) ResourceHealthEvents(ctx context.Context, modelID, resourceID string, from, to time.Time) ([]healthmodels.ResourceHealthEvent, error) {
	r, err := feature[healthmodels.ResourceHealthSource](o.Sources.For, modelID, "Resource Health")
	if err != nil {
		return nil, err
	}
	ctx, cancel := LiveReadContext(ctx)
	defer cancel()
	return r.ResourceHealthEvents(ctx, resourceID, from, to)
}

// Annotations: the notes on modelID's entities, from that model's source.
func (o Optional) Annotations(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Annotation, error) {
	a, err := feature[healthmodels.Annotator](o.Sources.For, modelID, "annotations")
	if err != nil {
		return nil, err
	}
	return a.Annotations(ctx, modelID, entityName, from, to)
}

// ResourceTenants: the tenants of resources of modelID's entities, from that model's source.
func (o Optional) ResourceTenants(ctx context.Context, modelID string, ids []string) (map[string]string, error) {
	t, err := feature[healthmodels.TenantResolver](o.Sources.For, modelID, "resource tenants")
	if err != nil {
		return nil, err
	}
	ctx, cancel := LiveReadContext(ctx)
	defer cancel()
	return t.ResourceTenants(ctx, ids)
}

// ReadAt is when the poll last read modelID, from its source (healthmodels.Polled); false for a source without a poll
// and for a model it hasn't read yet.
func (o Optional) ReadAt(ctx context.Context, modelID string) (time.Time, bool) {
	p, err := feature[healthmodels.Polled](o.Sources.For, modelID, "a poll")
	if err != nil {
		return time.Time{}, false
	}
	return p.ReadAt(ctx, modelID)
}

func (o Optional) WithDefinitions(ctx context.Context, modelID string, e *healthmodels.Entity) error {
	src, err := o.Sources.For(modelID)
	if err != nil {
		return err
	}
	if d, ok := src.(healthmodels.DefinitionResolver); ok {
		return d.WithDefinitions(ctx, modelID, e)
	}
	return nil // nothing to fill in
}

// CheckAccess tests every source that can be tested; the count is their sum.
func (o Optional) CheckAccess(ctx context.Context) (int, error) {
	total, found := 0, false
	for _, src := range o.Sources {
		a, ok := src.(healthmodels.AccessChecker)
		if !ok {
			continue
		}
		found = true
		n, err := a.CheckAccess(ctx)
		if err != nil {
			return 0, err
		}
		total += n
	}
	if !found {
		return 0, ErrNotSupported("connection test")
	}
	return total, nil
}

// NestedRef is the health model an entity nests: its ID, its name and the entity of it that the entity references
// ("" for its root). Zero for an entity that nests none.
type NestedRef struct{ ID, Name, Entity string }

// NestedModel: the model that e, one of modelID's entities, nests, from that model's source (healthmodels.Nester);
// the name from the nested model's own source (Sources.ModelName). Zero for a source without nested models.
func (o Optional) NestedModel(modelID string, e healthmodels.Entity) NestedRef {
	n, err := feature[healthmodels.Nester](o.Sources.For, modelID, "nested entities")
	if err != nil {
		return NestedRef{}
	}
	id, entity := n.NestedModel(e)
	if id == "" {
		return NestedRef{}
	}
	return NestedRef{ID: id, Name: o.Sources.ModelName(id), Entity: entity}
}

// NestedTarget is the entity of the nested model that the row stands for: the one the entity references, else the
// nested model's root entity by its real name (the model's name is only a hint, healthmodels.RootEntity). "" when the
// model can't be read.
func (o Optional) NestedTarget(ctx context.Context, n NestedRef) string {
	if n.Entity != "" || n.ID == "" {
		return n.Entity
	}
	entities, err := o.Sources.Entities(ctx, n.ID)
	if err != nil {
		return ""
	}
	rels, err := o.Sources.Relationships(ctx, n.ID)
	if err != nil {
		return ""
	}
	return healthmodels.RootEntity(entities, rels, n.Name)
}

// EntityResource: the resource of one of modelID's entities and its type, from that model's source; "", "" when
// the source has none.
func (o Optional) EntityResource(modelID string, e healthmodels.Entity) (id, resourceType string) {
	r, err := feature[healthmodels.ResourceTyper](o.Sources.For, modelID, "entity resources")
	if err != nil {
		return "", ""
	}
	return r.EntityResource(e)
}

// DataQuery is the signal's own query, from the source that owns the model.
func (o Optional) DataQuery(ctx context.Context, modelID string, e healthmodels.Entity, s healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	q, err := feature[healthmodels.SignalQuerier](o.Sources.For, modelID, "signal queries")
	if err != nil {
		return healthmodels.SignalDataQuery{}, err
	}
	return q.DataQuery(ctx, modelID, e, s)
}

// SignalData is the data behind the signal, read by the source that owns the model.
func (o Optional) SignalData(ctx context.Context, modelID string, e healthmodels.Entity, s healthmodels.Signal, from, to time.Time, interval time.Duration) (healthmodels.SignalSeries, error) {
	r, err := feature[healthmodels.SignalDataReader](o.Sources.For, modelID, "signal data")
	if err != nil {
		return healthmodels.SignalSeries{}, err
	}
	return r.SignalData(ctx, modelID, e, s, from, to, interval)
}
