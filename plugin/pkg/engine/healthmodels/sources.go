package healthmodels

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNoSource: no source owns the ID (a custom model's while there's no custom source, or an ID in no
// source's form).
var ErrNoSource = errors.New("no source")

// ErrNotReady: a source can't answer yet because it hasn't read its model since it started (a custom model's
// evaluator, after a start or a settings save). Views show Unknown meanwhile; reads that must not act on a partial
// picture (the alert rule's firedAlerts) fail with it, and the datasource answers those as "no data yet".
var ErrNotReady = errors.New("the model has not been evaluated yet")

// Sources is every source the datasource reads, in order. It is a Source itself: Models lists every source's
// models, and the other reads go to the source that owns the model ID (For). The first source that owns an ID
// gets it.
type Sources []Source

var _ Source = Sources(nil)

func (s Sources) owner(id string) Source {
	for _, src := range s {
		if src.Owns(id) {
			return src
		}
	}
	return nil
}

// For is the source that owns the model ID, or ErrNoSource ("no source for health model …").
func (s Sources) For(modelID string) (Source, error) {
	if src := s.owner(modelID); src != nil {
		return src, nil
	}
	return nil, fmt.Errorf("%w for health model %q", ErrNoSource, modelID)
}

// ForAlert is the source that owns the alert ID, or ErrNoSource ("no source for alert …").
func (s Sources) ForAlert(alertID string) (Source, error) {
	if src := s.owner(alertID); src != nil {
		return src, nil
	}
	return nil, fmt.Errorf("%w for alert %q", ErrNoSource, alertID)
}

func (s Sources) Owns(id string) bool { return s.owner(id) != nil }

// ModelName is the name the owning source gives the model ID, "" when no source owns it.
func (s Sources) ModelName(modelID string) string {
	if src := s.owner(modelID); src != nil {
		return src.ModelName(modelID)
	}
	return ""
}

// Namer names a source for logs and the Configuration page; without it a source is named by its Go type.
type Namer interface {
	SourceName() string
}

// Keyer gives a source a stable key (the datasource's modelSources query, and modelStatus's source): the same
// across restarts and settings changes, unlike the source's place in the list.
type Keyer interface {
	SourceKey() string
}

// Shared marks a source every datasource of the type serves alike (its models come from files, not from the
// datasource's connection): the app reads its models through one datasource only (the route), and a datasource that
// owns none of them leaves the source alone (the alerts rules' read).
type Shared interface {
	SharedAcrossDatasources()
}

// Typer labels the kind of model a source serves, for the Type column and the model pickers' descriptions: the
// source's own words, not a code ("Azure Monitor", "Custom").
type Typer interface {
	SourceType() string
}

// Unavailabler marks a source standing in for one whose settings don't work (Azure without credentials): it owns the
// IDs and answers every read with the error, so the Configuration page doesn't offer that source's settings.
type Unavailabler interface {
	Unavailable() error
}

// Configured says whether the source works as set up: false for a stand-in (Unavailabler).
func Configured(src Source) bool {
	_, off := src.(Unavailabler)
	return !off
}

// SourceType is the source's label (Typer), "" without one.
func SourceType(src Source) string {
	if t, ok := src.(Typer); ok {
		return t.SourceType()
	}
	return ""
}

// SourceName is the source's name (Namer).
func SourceName(src Source) string {
	if n, ok := src.(Namer); ok {
		return n.SourceName()
	}
	return fmt.Sprintf("%T", src)
}

// Key is the key of the source at index i of the sources: its Keyer's, else its place ("source-1"). The first source
// with a key keeps it, so two sources with one key can't both be asked for.
func (s Sources) Key(i int) string {
	if k, ok := s[i].(Keyer); ok && k.SourceKey() != "" {
		return k.SourceKey()
	}
	return fmt.Sprintf("source-%d", i+1)
}

// SourceError is one source's failure to list its models. Its message is the source's error's.
type SourceError struct {
	Source string
	Err    error
}

func (e *SourceError) Error() string { return e.Err.Error() }
func (e *SourceError) Unwrap() error { return e.Err }

// Models lists every source's models, in source order. A source that fails doesn't hide the others: the list
// has what was read and the error joins a *SourceError per failed source (SourceErrors).
func (s Sources) Models(ctx context.Context) ([]Model, error) {
	list, _, err := s.List(ctx)
	return list, err
}

// Listing is how one source's listing of its models went (Sources.List), in source order.
type Listing struct {
	// Models is how many it listed; Invalid how many definitions it could not load (DefinitionChecker)
	Models, Invalid int
	Err             error
}

// Complete is whether the listing can vouch for the models it lacks: it answered without an error, with at least one
// model (an empty answer is also what a lost permission gives) and without definitions left out.
func (l Listing) Complete() bool { return l.Err == nil && l.Models > 0 && l.Invalid == 0 }

// List is Models with how each source's listing went, one Listing per source.
func (s Sources) List(ctx context.Context) ([]Model, []Listing, error) {
	var list []Model
	var errs []error
	listings := make([]Listing, len(s))
	for i, src := range s {
		m, err := src.Models(ctx)
		if c, ok := src.(DefinitionChecker); ok {
			listings[i].Invalid = len(c.InvalidDefinitions(ctx))
		}
		if err != nil {
			listings[i].Err = err
			errs = append(errs, &SourceError{Source: SourceName(src), Err: err})
			continue
		}
		listings[i].Models = len(m)
		srcKey := s.Key(i)
		for i := range m {
			if m[i].Type == "" {
				m[i].Type = SourceType(src)
			}
			m[i].Source = srcKey
		}
		list = append(list, m...)
	}
	return list, listings, errors.Join(errs...)
}

// Judged is whether the listing of the source that owns the model ID (listings from List) is complete, so the ID's
// absence from the list means the model is gone. False for an ID no source owns.
func (s Sources) Judged(listings []Listing, modelID string) bool {
	for i, src := range s {
		if src.Owns(modelID) {
			return i < len(listings) && listings[i].Complete()
		}
	}
	return false
}

// SourceErrors are the failed sources in an error from Sources.Models.
func SourceErrors(err error) []*SourceError {
	var out []*SourceError
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range j.Unwrap() {
			out = append(out, SourceErrors(e)...)
		}
	} else if se := (*SourceError)(nil); errors.As(err, &se) {
		out = append(out, se)
	}
	return out
}

func (s Sources) Entities(ctx context.Context, modelID string) ([]Entity, error) {
	src, err := s.For(modelID)
	if err != nil {
		return nil, err
	}
	return src.Entities(ctx, modelID)
}

func (s Sources) Entity(ctx context.Context, modelID, name string) (*Entity, error) {
	src, err := s.For(modelID)
	if err != nil {
		return nil, err
	}
	return src.Entity(ctx, modelID, name)
}

func (s Sources) Relationships(ctx context.Context, modelID string) ([]Relationship, error) {
	src, err := s.For(modelID)
	if err != nil {
		return nil, err
	}
	return src.Relationships(ctx, modelID)
}

func (s Sources) EntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (string, []Transition, string, error) {
	src, err := s.For(modelID)
	if err != nil {
		return "", nil, "", err
	}
	return src.EntityHistory(ctx, modelID, entityName, from, to)
}

func (s Sources) SignalHistory(ctx context.Context, modelID, entityName, signalName string, from, to time.Time) ([]SignalPoint, Stats, error) {
	src, err := s.For(modelID)
	if err != nil {
		return nil, Stats{}, err
	}
	return src.SignalHistory(ctx, modelID, entityName, signalName, from, to)
}
