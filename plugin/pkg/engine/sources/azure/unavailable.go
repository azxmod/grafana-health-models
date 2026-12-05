package azurehm

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Unavailable stands in for the Azure source when the datasource's Azure settings don't work (no credentials, a
// missing secret): it owns Azure's IDs and has every feature the Azure source has, and every read is err, so Azure
// models and alerts say why (the alert rule fails rather than going quiet) while other sources' models still work.
func Unavailable(err error) healthmodels.Source { return unavailable{err} }

type unavailable struct{ err error }

var (
	_ healthmodels.Source               = unavailable{}
	_ healthmodels.Namer                = unavailable{}
	_ healthmodels.AlertSource          = unavailable{}
	_ healthmodels.Acknowledger         = unavailable{}
	_ healthmodels.ResourceHealthSource = unavailable{}
	_ healthmodels.TenantResolver       = unavailable{}
	_ healthmodels.DefinitionResolver   = unavailable{}
	_ healthmodels.AccessChecker        = unavailable{}
	_ healthmodels.Nester               = unavailable{}
	_ healthmodels.ResourceTyper        = unavailable{}
	_ healthmodels.Annotator            = unavailable{}
	_ healthmodels.Unavailabler         = unavailable{}
)

func (u unavailable) Annotations(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Annotation, error) {
	return nil, u.err
}

func (u unavailable) Unavailable() error                                   { return u.err }
func (u unavailable) SourceType() string                                   { return (&Service{}).SourceType() }
func (u unavailable) SourceName() string                                   { return (&Service{}).SourceName() }
func (u unavailable) SourceKey() string                                    { return (&Service{}).SourceKey() }
func (u unavailable) Owns(id string) bool                                  { return (&Service{}).Owns(id) }
func (u unavailable) Retention() time.Duration                             { return Retention }
func (u unavailable) ModelName(id string) string                           { return (&Service{}).ModelName(id) }
func (u unavailable) Models(context.Context) ([]healthmodels.Model, error) { return nil, u.err }
func (u unavailable) Entities(context.Context, string) ([]healthmodels.Entity, error) {
	return nil, u.err
}
func (u unavailable) Entity(context.Context, string, string) (*healthmodels.Entity, error) {
	return nil, u.err
}
func (u unavailable) Relationships(context.Context, string) ([]healthmodels.Relationship, error) {
	return nil, u.err
}
func (u unavailable) EntityHistory(context.Context, string, string, time.Time, time.Time) (string, []healthmodels.Transition, string, error) {
	return "", nil, "", u.err
}
func (u unavailable) SignalHistory(context.Context, string, string, string, time.Time, time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	return nil, healthmodels.Stats{}, u.err
}

func (u unavailable) Alerts(context.Context, string, string, time.Time, time.Time) ([]healthmodels.Alert, error) {
	return nil, u.err
}
func (u unavailable) FiredAlerts(context.Context, time.Time) ([]healthmodels.Alert, error) {
	return nil, u.err
}
func (u unavailable) AlertByID(context.Context, string) (healthmodels.AlertDetails, error) {
	return healthmodels.AlertDetails{}, u.err
}
func (u unavailable) Acknowledge(context.Context, string, []healthmodels.Model) (healthmodels.AlertDetails, error) {
	return healthmodels.AlertDetails{}, u.err
}
func (u unavailable) ResourceHealthEvents(context.Context, string, time.Time, time.Time) ([]healthmodels.ResourceHealthEvent, error) {
	return nil, u.err
}
func (u unavailable) ResourceTenants(context.Context, []string) (map[string]string, error) {
	return nil, u.err
}
func (u unavailable) WithDefinitions(context.Context, string, *healthmodels.Entity) error {
	return u.err
}
func (u unavailable) CheckAccess(context.Context) (int, error) { return 0, u.err }

// NestedModel and EntityResource read nothing: as the Azure source.
func (u unavailable) NestedModel(e healthmodels.Entity) (string, string) {
	return (&Service{}).NestedModel(e)
}
func (u unavailable) EntityResource(e healthmodels.Entity) (string, string) {
	return (&Service{}).EntityResource(e)
}
