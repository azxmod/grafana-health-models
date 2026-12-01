package custom

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// DirEnv is the directory with the model files: [plugin.azxmod-healthmodels-datasource] custom_models_dir. Unset:
// no custom models.
const DirEnv = "GF_PLUGIN_CUSTOM_MODELS_DIR"

// Dir is the directory with the model files from the environment, "" when unset.
func Dir() string { return os.Getenv(DirEnv) }

// Source serves the models in its directory's YAML files and the stored ones (stored.go) (*.yaml, *.yml, also in subdirectories; hidden ones are
// skipped). It reads them on the first read and again, when a file was added, changed or removed, on a read at
// least Rescan after the last look. A file that doesn't validate is left out (InvalidDefinitions has its errors,
// logged once per change); the others are still served.
type Source struct {
	dir string
	// Rescan is how long the files are used before the directory is looked at again.
	Rescan time.Duration
	now    func() time.Time

	mu      sync.Mutex
	checked time.Time
	stamp   string
	byName  map[string]*format.Model
	names   []string // sorted
	invalid []healthmodels.InvalidDefinition
	dirErr  error
	logged  map[string]string // each file's errors as last logged
	folder  map[string]string // the models the folder's files define, name → file
	stored  StoredModels
	// storedList is the last read of the stored models; a failed read keeps it
	storedList    []Stored
	storedKnown   bool      // a read has worked
	storedAt      time.Time // the last try
	storedFailing bool      // the last try failed (logged once)
	storedWhy     string    // why the last try failed
	storedSince   time.Time // the first try, when the stored models are still unknown
	fetchMu       sync.Mutex

	evals       Evaluations
	remote      Remote
	annotations AnnotationReader
}

var (
	_ healthmodels.Source            = (*Source)(nil)
	_ healthmodels.Namer             = (*Source)(nil)
	_ healthmodels.DefinitionChecker = (*Source)(nil)
	_ healthmodels.ResourceTyper     = (*Source)(nil)
	_ healthmodels.Nester            = (*Source)(nil)
)

// New is the source for the model files in dir, read at once (so their errors are logged on start).
func New(dir string) *Source {
	s := &Source{dir: dir, Rescan: 10 * time.Second, now: time.Now, logged: map[string]string{}}
	s.load()
	return s
}

func (s *Source) SourceName() string { return "Custom health models" }

// SourceKey is the key the datasource gives the source (healthmodels.Keyer).
func (s *Source) SourceKey() string { return format.SourceKey }

// SharedAcrossDatasources: every datasource serves the same files (healthmodels.Shared).
func (s *Source) SharedAcrossDatasources() {}

// SourceType is how the UI calls custom models.
func (s *Source) SourceType() string { return "Custom" }

// Owns: custom model IDs are "custom/<name>".
func (s *Source) Owns(id string) bool {
	return strings.HasPrefix(id, format.Prefix)
}

// ExcludesMaintenance: the datasource computes custom models' objectives, so a window can leave its time out
// (healthmodels.ObjectiveExcluder).
func (s *Source) ExcludesMaintenance() {}

// ModelName is the name in the ID, "" when it isn't a custom model's.
func (s *Source) ModelName(modelID string) string {
	name := strings.TrimPrefix(modelID, format.Prefix)
	if !s.Owns(modelID) || !format.ValidName(name) {
		return ""
	}
	return name
}

func (s *Source) Models(ctx context.Context) ([]healthmodels.Model, error) {
	s.lock(ctx)
	defer s.mu.Unlock()
	if s.dirErr != nil {
		return nil, s.dirErr
	}
	list := make([]healthmodels.Model, 0, len(s.names))
	for _, n := range s.names {
		list = append(list, s.byName[n].Model)
	}
	return list, nil
}

func (s *Source) InvalidDefinitions(ctx context.Context) []healthmodels.InvalidDefinition {
	s.lock(ctx)
	defer s.mu.Unlock()
	out := append([]healthmodels.InvalidDefinition(nil), s.invalid...)
	if s.storedUnknown() {
		why := s.storedWhy
		if why == "" {
			why = "no answer yet"
		}
		out = append(out, healthmodels.InvalidDefinition{Name: "api (models made through the API)",
			Errors: []string{"the models made through the API are not read yet: " + why}})
	}
	return out
}

func (s *Source) model(ctx context.Context, modelID string) (*format.Model, error) {
	name := s.ModelName(modelID)
	if name == "" {
		return nil, fmt.Errorf("invalid custom health model ID %q", modelID)
	}
	s.lock(ctx)
	defer s.mu.Unlock()
	if s.dirErr != nil {
		return nil, s.dirErr
	}
	m, ok := s.byName[name]
	if !ok {
		if s.storedUnknown() {
			return nil, ErrStoredUnknown
		}
		return nil, fmt.Errorf("no custom health model %q", name)
	}
	return m, nil
}

func (s *Source) Entities(ctx context.Context, modelID string) ([]healthmodels.Entity, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, err
	}
	states, err := s.states(ctx, m)
	if err != nil {
		return nil, err
	}
	out := make([]healthmodels.Entity, len(m.Entities))
	for i, e := range m.Entities {
		out[i] = withStatus(e, states)
	}
	return out, nil
}

// DefinitionEntities are the model's entities as the file defines them (healthmodels.DefinitionReader).
func (s *Source) DefinitionEntities(ctx context.Context, modelID string) ([]healthmodels.Entity, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, err
	}
	return append([]healthmodels.Entity(nil), m.Entities...), nil
}

// NestsOtherSources: a custom entity can nest a model of another source (healthmodels.NestsOtherSources).
func (s *Source) NestsOtherSources() {}

// Stamp changes when a file was added, changed or removed (healthmodels.Stamper).
func (s *Source) Stamp(ctx context.Context) string {
	s.lock(ctx)
	defer s.mu.Unlock()
	return s.stamp
}

func (s *Source) Entity(ctx context.Context, modelID, name string) (*healthmodels.Entity, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, err
	}
	e, err := m.Entity(name)
	if err != nil {
		return nil, err
	}
	states, err := s.states(ctx, m)
	if err != nil {
		return nil, err
	}
	e2 := withStatus(*e, states)
	return &e2, nil
}

func (s *Source) Relationships(ctx context.Context, modelID string) ([]healthmodels.Relationship, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, err
	}
	return append([]healthmodels.Relationship(nil), m.Relationships...), nil
}

// EntityHistory: the evaluator's stored changes; Unknown throughout without an evaluator.
func (s *Source) EntityHistory(ctx context.Context, modelID, entityName string, from, to time.Time) (string, []healthmodels.Transition, string, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return "", nil, "", err
	}
	if _, err := m.Entity(entityName); err != nil {
		return "", nil, "", err
	}
	// An entity that is only the nested model of another source has that model's root history, from its source's
	// recorded copy, also for the time before this model was evaluated
	if start, trs, end, ok := s.externalEntityHistory(ctx, m, entityName, from, to); ok {
		return start, trs, end, nil
	}
	ev := s.evaluations()
	if ev == nil {
		return "Unknown", nil, "Unknown", nil
	}
	return ev.EntityHistory(ctx, m.Model.Name, entityName, from, to)
}

// SignalHistory: the evaluator's stored points; none without an evaluator.
func (s *Source) SignalHistory(ctx context.Context, modelID, entityName, signalName string, from, to time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, healthmodels.Stats{}, err
	}
	e, err := m.Entity(entityName)
	if err != nil {
		return nil, healthmodels.Stats{}, err
	}
	if signalName == format.NestedSignal(entityName) {
		return s.nestedHistory(ctx, m, entityName, from, to)
	}
	if e.Properties.SignalGroups.FindSignal(signalName) == nil {
		return nil, healthmodels.Stats{}, fmt.Errorf("entity %q has no signal %q", entityName, signalName)
	}
	ev := s.evaluations()
	if ev == nil {
		return nil, healthmodels.Stats{}, nil
	}
	pts, err := ev.SignalHistory(ctx, m.Model.Name, entityName, signalName, from, to)
	return pts, healthmodels.Stats{}, err
}

var _ healthmodels.SignalQuerier = (*Source)(nil)

// DataQuery is the signal's own datasource and query, as the evaluator runs it.
func (s *Source) DataQuery(_ context.Context, _ string, _ healthmodels.Entity, sig healthmodels.Signal) (healthmodels.SignalDataQuery, error) {
	if sig.Datasource == nil {
		return healthmodels.SignalDataQuery{Note: "not charted: the signal has no datasource"}, nil
	}
	return healthmodels.SignalDataQuery{Datasource: sig.Datasource, Query: sig.Query}, nil
}

// EntityResource has no resource ID (a custom entity has no Azure resource) and the entity's resourceType, if the
// file names one, for the cards' names and icons.
func (s *Source) EntityResource(e healthmodels.Entity) (id, resourceType string) {
	return "", e.Properties.ResourceType
}

// NestedModel is the model the entity nests, from its nests field: its ID and the entity taken, "" for the root.
func (s *Source) NestedModel(e healthmodels.Entity) (modelID, entity string) {
	if n := e.Properties.Nests; n != nil {
		if n.Source != "" {
			return n.ModelID, "" // the evaluator's find, set when the entity was served (withNestedModel)
		}
		return n.ModelID, n.Entity
	}
	return "", ""
}
