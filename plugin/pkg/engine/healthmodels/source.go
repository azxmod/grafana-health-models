package healthmodels

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Source is where health models come from: Azure health models (pkg/engine/sources/azure) today, custom ones later
// (docs/contributing/design/custom-health-models.md). The datasource reads models only through it, so every view works with any source.
// Model IDs say their source: each source has its own form of ID, and the datasource picks the source by asking
// each one (Sources).
type Source interface {
	// Owns says whether id is in this source's form: one of its model IDs, or the ID of an alert it raised. It
	// doesn't validate the ID (the source's reads do) or read anything.
	Owns(id string) bool
	// Models lists every model the source can read.
	Models(ctx context.Context) ([]Model, error)
	// ModelName is the name of the model with that ID (its Model.Name), without reading anything: also for a model
	// that isn't in Models, such as a nested model the identity can't read. "" for an ID that isn't one of its
	// models'.
	ModelName(modelID string) string
	Entities(ctx context.Context, modelID string) ([]Entity, error)
	Entity(ctx context.Context, modelID, name string) (*Entity, error)
	Relationships(ctx context.Context, modelID string) ([]Relationship, error)
	// EntityHistory is the entity's state at from, its changes in [from, to] and its state at to.
	EntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (startState string, transitions []Transition, endState string, err error)
	// SignalHistory is the signal's points in [from, to], oldest first.
	SignalHistory(ctx context.Context, modelID, entityName, signalName string, from, to time.Time) ([]SignalPoint, Stats, error)
}

// The features only some sources have. A handler asks for one with a type assertion; a source without it has no
// such feature.

// AlertSource has the alerts its models raised (Azure Monitor alerts for Azure health models).
type AlertSource interface {
	// Alerts raised by the model in [from, to], newest first; entityName filters by entity ("": all).
	Alerts(ctx context.Context, modelID, entityName string, from, to time.Time) ([]Alert, error)
	// FiredAlerts is every alert still fired, raised since since by any model, newest first, with ModelID set.
	FiredAlerts(ctx context.Context, since time.Time) ([]Alert, error)
}

// AlertMatcher is an AlertSource whose alerts name their model by something that may not match a listed model's ID
// (Azure: the resource group the model had when its alert rule was made).
type AlertMatcher interface {
	AlertSource
	// UnmatchedAlerts is the alerts still fired, raised since since, that belong to none of the source's listed models:
	// their ModelID is what the alert names.
	UnmatchedAlerts(ctx context.Context, since time.Time) ([]Alert, error)
}

// AlertsFromStates marks an AlertSource that raises its alerts from the health states (custom models), for the entities
// that define alerts, where Azure Monitor raises them itself. Every model of such a source alerts through Grafana; the
// model has no alerts source to choose (HasAlertsChoice).
type AlertsFromStates interface {
	AlertSource
	RaisesAlertsFromStates()
}

// Acknowledger acknowledges an alert in its source.
type Acknowledger interface {
	AlertByID(ctx context.Context, id string) (AlertDetails, error)
	// Acknowledge acknowledges the alert if it was raised by one of the visible models.
	Acknowledge(ctx context.Context, id string, visible []Model) (AlertDetails, error)
}

// ResourceHealthSource has the Resource Health events of an entity's Azure resource.
type ResourceHealthSource interface {
	// ResourceHealthEvents lists the events; ErrResourceHealthUnsupported when Resource Health doesn't cover the
	// resource's type (not a failure: the entity just has none).
	ResourceHealthEvents(ctx context.Context, resourceID string, from, to time.Time) ([]ResourceHealthEvent, error)
}

// ErrResourceHealthUnsupported: Resource Health doesn't cover the resource's type (a health model, for one).
var ErrResourceHealthUnsupported = errors.New("Resource Health doesn't cover this resource type")

// ResourceHealthCoverage tells per entity whether Resource Health can have events for it, so a view offers the tab only
// where it can. A ResourceHealthSource without it covers every entity.
type ResourceHealthCoverage interface {
	ResourceHealthCovers(e Entity) bool
}

// TenantResolver knows the tenant of resources, for links that open in the right directory.
type TenantResolver interface {
	ResourceTenants(ctx context.Context, ids []string) (map[string]string, error)
}

// TenantNamer knows the display names of the tenants its models live in (tenant ID in lower case to name). A tenant it
// doesn't return has no name; an answer may be empty.
type TenantNamer interface {
	TenantNames(ctx context.Context) (map[string]string, error)
}

// DefinitionResolver fills in what an entity's signals take from shared signal definitions.
type DefinitionResolver interface {
	WithDefinitions(ctx context.Context, modelID string, e *Entity) error
}

// SignalQuerier says how a signal's own data is read: on a Grafana datasource of its own (a custom model's), or by
// the source itself (SignalDataReader). The entity view's chart per signal asks first (docs/contributing/design/signal-charts.md).
type SignalQuerier interface {
	// DataQuery is the query of s, a signal of e (its definition already filled in, DefinitionResolver). A signal
	// the source can't read comes back with Note saying why, not as an error.
	DataQuery(ctx context.Context, modelID string, e Entity, s Signal) (SignalDataQuery, error)
}

// SignalDataQuery is a signal's own query: Datasource and Query (a Grafana datasource's query model), or Reads (the
// source reads the data itself, SignalDataReader), or neither, with Note saying why.
type SignalDataQuery struct {
	Datasource *DatasourceRef  `json:"datasource,omitempty"`
	Query      json.RawMessage `json:"query,omitempty"`
	Reads      bool            `json:"reads,omitempty"`
	// Recorded: the chart also shows the values the model recorded, next to the datasource's line.
	Recorded bool `json:"recorded,omitempty"`
	// Info is a line the chart shows as a notice while it still has data (why the better data isn't used).
	Info string `json:"info,omitempty"`
	// Note says why the signal has no chart ("not charted: …").
	Note string `json:"note,omitempty"`
}

// SignalDataReader reads the data behind a signal itself, as the identity the source reads its models with.
type SignalDataReader interface {
	// SignalData is the values of s, a signal of e, in [from, to], about interval apart, oldest first. The source
	// narrows interval to what the underlying service has.
	SignalData(ctx context.Context, modelID string, e Entity, s Signal, from, to time.Time, interval time.Duration) (SignalSeries, error)
}

// SignalSeries is one series of a signal's data.
type SignalSeries struct {
	Times []time.Time
	// Values are NaN for a point the source couldn't read (a gap in the chart, not a zero).
	Values []float64
	// Per says what the values are when they aren't the signal's own window's ("per 5 min, averaged over 15-min
	// buckets", "recorded by the health model"); the chart puts it in the series' name. "": the signal's own window.
	Per string
	// Info is a notice for the chart ("" none): why the signal's own query isn't the line.
	Info string
}

// NotChartedError is a signal whose data can't be charted so that it matches what the model evaluates, found while
// reading it. The chart shows Note ("not charted: …"), not an error.
type NotChartedError struct{ Note string }

func (e NotChartedError) Error() string { return e.Note }

// AccessChecker tests the source's connection (the datasource's Save & test), with a count to report.
type AccessChecker interface {
	CheckAccess(ctx context.Context) (int, error)
}

// Nester has entities that nest another health model (Azure: an Azure resource entity whose resource is a health
// model, Microsoft's "Nested health models"). The nesting entity's state is the nested model's (root) state.
type Nester interface {
	// NestedModel is the model e nests and the entity of it that e references, "" for its root; "", "" for an
	// entity that nests none.
	NestedModel(e Entity) (modelID, entity string)
}

// DefinitionReader reads a model's entities as defined, without their states (custom models: no evaluator is asked),
// for what only needs the definition, such as which models nest which.
type DefinitionReader interface {
	DefinitionEntities(ctx context.Context, modelID string) ([]Entity, error)
}

// SnapshotReader is a Polled source's read of a model's entities from the poll's snapshot only, never from the source
// itself: ok is false when the poll hasn't stored the model (or the app can't answer). The references index builds from
// it, so it never makes a live read.
type SnapshotReader interface {
	SnapshotEntities(ctx context.Context, modelID string) (entities []Entity, readAt time.Time, ok bool)
}

// NestsOtherSources marks a source whose entities can nest the models of other sources (custom models can nest an Azure
// health model): when its listing fails or leaves definitions out, the references it holds are unknown.
type NestsOtherSources interface {
	NestsOtherSources()
}

// Stamper says when what a source serves changed: its stamp stays the same until a model was added, changed or removed;
// an empty stamp says it can't tell.
type Stamper interface {
	Stamp(ctx context.Context) string
}

// DefinitionChecker has model definitions it couldn't load (custom: model files that don't validate), for the
// Configuration page and the logs. Such a model isn't in Models until its definition is fixed.
type DefinitionChecker interface {
	InvalidDefinitions(ctx context.Context) []InvalidDefinition
}

// InvalidDefinition is one model definition that couldn't be loaded: what it is (a file's path in the source's
// directory) and every error found, each saying where.
type InvalidDefinition struct {
	Name   string
	Errors []string
}

// ResourceTyper knows an entity's resource and its type (Azure: the entity's Azure resource and its ARM type), for
// the dashboards the app's settings map resource types to.
type ResourceTyper interface {
	// EntityResource returns the entity's resource ID and type, or "", "" when it has none. The ID may be empty while
	// the type is set (a custom entity has a type and no resource).
	EntityResource(e Entity) (id, resourceType string)
}

// ResourceHealthEvent is one Resource Health availability status: a state change or an impacting event.
type ResourceHealthEvent struct {
	Properties struct {
		AvailabilityState string `json:"availabilityState"`
		Title             string `json:"title"`
		Summary           string `json:"summary"`
		ReasonType        string `json:"reasonType"`
		ReasonChronicity  string `json:"reasonChronicity"`
		HealthEventCause  string `json:"healthEventCause"`
		// The API spells it "occuredTime".
		OccurredTime time.Time `json:"occuredTime"`
	} `json:"properties"`
}

// Annotation is a note on an entity's timeline: a deploy, an incident note, a change. A person or a pipeline adds it
// in the source (Azure: an entity's data annotation; custom models: a Grafana annotation tagged with the model and
// the entity), so it's not a state change.
type Annotation struct {
	Time time.Time
	// TimeEnd, when set, makes the note a region from Time to TimeEnd (a maintenance window), drawn as a band.
	TimeEnd time.Time
	// Entity is the name of the entity the note is on.
	Entity string
	// Title is the entity's display name when the source has it (a read of the model), else "".
	Title string
	Text  string
	// Tags are the note's details as key=value; a tag without a value has "" (custom models: Grafana's plain tags).
	Tags map[string]string
}

// Annotator has the annotations on a model's entities.
type Annotator interface {
	// Annotations on the model's entities in [from, to], oldest first; entityName filters by entity ("": all).
	Annotations(ctx context.Context, modelID, entityName string, from, to time.Time) ([]Annotation, error)
}

// HasAlertsChoice reports whether a source's alerts are the model's choice: it has alerts (AlertSource) that need
// configuring (Azure's alert rules), where a source with AlertsFromStates raises them from health states always.
// Such a source's models can be set to Grafana alerts, which StateAlerts raises. src may be nil.
func HasAlertsChoice(src Source) bool {
	if _, ok := src.(AlertsFromStates); ok {
		return false
	}
	_, ok := src.(AlertSource)
	return ok
}

// ObjectiveExcluder is a source whose models' health objectives the datasource computes from the state history, so it can
// leave a maintenance window's time out of them (every maintenance window covering a commitment). A source whose objectives are computed
// elsewhere (Azure) doesn't have it, and its objectives are shown as they are.
type ObjectiveExcluder interface {
	// ExcludesMaintenance marks the source: its models' objectives leave maintenance out.
	ExcludesMaintenance()
}
