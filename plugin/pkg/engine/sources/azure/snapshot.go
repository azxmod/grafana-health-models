package azurehm

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The poll (docs/contributing/design/azure-source.md#the-poll): the app's recorder reads every model each minute (PollModels,
// PollModel: Azure itself) and stores what it read; the reads below answer from there (the app's resource, through
// healthmodels.Snapshots) and ask Azure only for what the poll hasn't stored yet. A snapshot that wasn't renewed for
// healthmodels.SnapshotStaleAfter answers with every state Unknown.

// snapshots is what the Service reads the poll's snapshots with, and what it remembers of them.
type snapshots struct {
	mu   sync.Mutex
	from healthmodels.Snapshots
	// served is when each model's snapshot was last read, by model ID as asked: the model's entities came from the
	// poll, with their signal definitions filled in
	served map[string]time.Time
}

// SetSnapshots is where the poll's snapshots are read (the app's resource); without it every read asks Azure.
func (s *Service) SetSnapshots(from healthmodels.Snapshots) {
	s.snaps.mu.Lock()
	defer s.snaps.mu.Unlock()
	s.snaps.from = from
}

// snapshot reads the model's snapshot: ok is false when there is none (or the app can't answer), and the caller
// asks Azure. States are Unknown when it is stale.
func (s *Service) snapshot(ctx context.Context, modelID string) (snap healthmodels.ModelSnapshot, readAt time.Time, ok bool) {
	s.snaps.mu.Lock()
	from := s.snaps.from
	s.snaps.mu.Unlock()
	if from == nil {
		return snap, readAt, false
	}
	// Only a model this datasource's own list has is answered from its snapshot: the snapshot is the owner's read, and
	// what another datasource's identity may see is not this one's to show. The ID may be spelled otherwise than the
	// model list's (ARM IDs ignore case).
	models, _, listed, err := s.snapshotModels(ctx)
	var stored healthmodels.StoredSnapshot
	found := false
	if err == nil && listed {
		for _, m := range models {
			if strings.EqualFold(m.ID, modelID) {
				stored, found, err = from.Snapshot(ctx, healthmodels.SnapshotModel, m.ID)
				break
			}
		}
	}
	if err != nil {
		slog.Warn("The poll's snapshot can't be read; asking Azure", "error", err)
		s.notServed(modelID)
		return snap, readAt, false
	}
	if !found || json.Unmarshal(stored.Body, &snap) != nil {
		s.notServed(modelID)
		return snap, readAt, false
	}
	s.snaps.mu.Lock()
	if s.snaps.served == nil {
		s.snaps.served = map[string]time.Time{}
	}
	s.snaps.served[modelID] = stored.ReadAt
	s.snaps.mu.Unlock()
	if healthmodels.Stale(stored.ReadAt, s.now()) {
		snap = snap.Unknowns()
	}
	return snap, stored.ReadAt, true
}

// notServed forgets that the model's entities came from a snapshot: those the caller reads from Azure itself need their
// signal definitions (WithDefinitions) again.
func (s *Service) notServed(modelID string) {
	s.snaps.mu.Lock()
	delete(s.snaps.served, modelID)
	s.snaps.mu.Unlock()
}

func (s *Service) snapshotModels(ctx context.Context) (models []healthmodels.Model, readAt time.Time, ok bool, err error) {
	s.snaps.mu.Lock()
	from := s.snaps.from
	s.snaps.mu.Unlock()
	if from == nil {
		return nil, readAt, false, nil
	}
	stored, found, err := from.Snapshot(ctx, healthmodels.SnapshotModels, "")
	if err != nil || !found {
		return nil, readAt, false, err
	}
	if err := json.Unmarshal(stored.Body, &models); err != nil {
		return nil, readAt, false, err
	}
	return models, stored.ReadAt, true, nil
}

// Models lists every health model the identity can read, as the poll last listed them; Azure itself before its
// first list.
func (s *Service) Models(ctx context.Context) ([]healthmodels.Model, error) {
	if models, _, ok, err := s.snapshotModels(ctx); ok && err == nil {
		return models, nil
	}
	return s.liveModels(ctx)
}

// Entities lists every entity of the model with its state, from the poll's snapshot.
func (s *Service) Entities(ctx context.Context, modelID string) ([]healthmodels.Entity, error) {
	if healthmodels.IsFresh(ctx) {
		return s.freshEntities.get(ctx, strings.ToLower(modelID), s.now, func() ([]healthmodels.Entity, error) {
			return s.liveEntities(ctx, modelID)
		})
	}
	if snap, _, ok := s.snapshot(ctx, modelID); ok {
		return snap.Entities, nil
	}
	return s.liveEntities(ctx, modelID)
}

// Entity is one entity of the model, from the poll's snapshot; an entity the poll hasn't seen is read from Azure.
func (s *Service) Entity(ctx context.Context, modelID, name string) (*healthmodels.Entity, error) {
	if !healthmodels.IsFresh(ctx) {
		if snap, _, ok := s.snapshot(ctx, modelID); ok {
			for i := range snap.Entities {
				if snap.Entities[i].Name == name {
					return &snap.Entities[i], nil
				}
			}
		}
	}
	// An entity the poll hasn't seen is read from Azure with its definitions to be filled in
	s.notServed(modelID)
	return s.liveEntity(ctx, modelID, name)
}

// Relationships lists every relationship of the model, from the poll's snapshot.
func (s *Service) Relationships(ctx context.Context, modelID string) ([]healthmodels.Relationship, error) {
	if healthmodels.IsFresh(ctx) {
		return s.freshRels.get(ctx, strings.ToLower(modelID), s.now, func() ([]healthmodels.Relationship, error) {
			return s.liveRelationships(ctx, modelID)
		})
	}
	if snap, _, ok := s.snapshot(ctx, modelID); ok {
		return snap.Relationships, nil
	}
	return s.liveRelationships(ctx, modelID)
}

// WithDefinitions fills in the query fields signals take from their signal definitions. The poll's snapshot has them
// filled in already, so an entity of one is left as it is: no read of Azure for a viewer.
func (s *Service) WithDefinitions(ctx context.Context, modelID string, e *healthmodels.Entity) error {
	s.snaps.mu.Lock()
	_, fromPoll := s.snaps.served[modelID]
	s.snaps.mu.Unlock()
	if fromPoll {
		return nil
	}
	return s.withDefinitions(ctx, modelID, e)
}

// ReadAt is when the poll last read the model.
func (s *Service) ReadAt(ctx context.Context, modelID string) (time.Time, bool) {
	_, at, ok := s.snapshot(ctx, modelID)
	return at, ok
}

// PollModels lists the models from Azure, whatever the snapshots say: what the poll stores.
func (s *Service) PollModels(ctx context.Context) ([]healthmodels.Model, error) {
	return s.liveModels(healthmodels.AsBackgroundRead(ctx))
}

// PollModel reads the model's entities, with their signal definitions' fields, and its relationships from Azure.
func (s *Service) PollModel(ctx context.Context, modelID string) (healthmodels.ModelSnapshot, error) {
	ctx = healthmodels.AsBackgroundRead(ctx)
	entities, err := s.liveEntities(ctx, modelID)
	if err != nil {
		return healthmodels.ModelSnapshot{}, err
	}
	rels, err := s.liveRelationships(ctx, modelID)
	if err != nil {
		return healthmodels.ModelSnapshot{}, err
	}
	for i := range entities {
		// A definition that can't be read leaves its signals as the model has them; the signal chart then falls back
		// to the recorded values
		if err := s.withDefinitions(ctx, modelID, &entities[i]); err != nil {
			slog.Debug("A signal definition can't be read", "entity", entities[i].Name, "error", err)
		}
	}
	return healthmodels.ModelSnapshot{Entities: entities, Relationships: rels}, nil
}

// SnapshotEntities are the model's entities from the poll's snapshot only, never from Azure (healthmodels.SnapshotReader).
func (s *Service) SnapshotEntities(ctx context.Context, modelID string) ([]healthmodels.Entity, time.Time, bool) {
	snap, at, ok := s.snapshot(ctx, modelID)
	return snap.Entities, at, ok
}

// Stamp changes when the poll lists the models again (healthmodels.Stamper): one read of the models' snapshot, so a
// cached answer that depends on the models' entities is checked at a minute's grain, not per model.
func (s *Service) Stamp(ctx context.Context) string {
	_, at, ok, err := s.snapshotModels(ctx)
	if err != nil || !ok {
		return "" // no snapshot to tell by: the cache goes by the clock
	}
	return at.UTC().Format(time.RFC3339Nano)
}
