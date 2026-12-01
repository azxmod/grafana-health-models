package custom

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// Remote is what the source reads from the other sources, for the entities that nest a model of one (nests.source):
// the datasource gives it the sources. The model itself is found by the evaluator (EntityStatus.NestedModel, one
// place for the state and the graph); the source reads only its history.
type Remote interface {
	// RootHistory is the history of the root of the model: its state at from, its changes in (from, to], from the
	// source's recorded copy.
	RootHistory(ctx context.Context, modelID string, from, to time.Time) (start string, transitions []healthmodels.Transition, end string, err error)
}

// SetRemote is where the models of other sources come from (see Remote).
func (s *Source) SetRemote(r Remote) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remote = r
}

func (s *Source) remoteSource() Remote {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.remote
}

// withNestedModel is the entity with the ID of the model of another source it stands for, as the evaluator found it
// by the name in the file ("" until it did), so NestedModel (which has no context to read states in) answers from the
// entity.
func withNestedModel(e healthmodels.Entity, st EntityStatus) healthmodels.Entity {
	if n := e.Properties.Nests; n != nil && n.Source != "" {
		c := *n
		c.ModelID = st.NestedModel
		e.Properties.Nests = &c
	}
	return e
}

// externalRoot is the model of another source an entity stands for: its ID (from the evaluator's states, "" when it
// wasn't found), since when it can't be read, and the Remote that reads its history.
func (s *Source) externalRoot(ctx context.Context, m *format.Model, entity string) (id string, since time.Time, r Remote, ok bool) {
	if _, isExt := m.External(entity); !isExt {
		return "", time.Time{}, nil, false
	}
	st, err := s.states(ctx, m)
	if err != nil {
		return "", time.Time{}, nil, false
	}
	id, since = st[entity].NestedModel, st[entity].NestedSince
	r = s.remoteSource()
	return id, since, r, id != "" && r != nil
}

// externalEntityHistory is the history of an entity whose state is only the root of a nested model of another
// source (no signals of its own, no children): that root's, from the source's recorded copy, and Unknown from when
// the model could not be read. ok is false for any other entity, or when the nested model can't be found or its
// history read (the evaluator's own history answers then).
func (s *Source) externalEntityHistory(ctx context.Context, m *format.Model, entity string, from, to time.Time) (start string, trs []healthmodels.Transition, end string, ok bool) {
	for _, rel := range m.Relationships {
		if rel.Properties.ParentEntityName == entity {
			return "", nil, "", false
		}
	}
	for _, e := range m.Entities {
		if e.Name == entity && len(e.Properties.SignalGroups.AllSignals()) > 0 {
			return "", nil, "", false
		}
	}
	id, since, r, found := s.externalRoot(ctx, m, entity)
	if !found {
		return "", nil, "", false
	}
	start, trs, end, err := r.RootHistory(ctx, id, from, to)
	if err != nil {
		return "", nil, "", false
	}
	if !since.IsZero() && !since.After(to) {
		start, trs, end = unknownFrom(start, trs, since, from)
	}
	return start, trs, end, true
}

// unknownFrom cuts the history at since and goes Unknown from there: the recorded state is not the nested model's
// while it can't be read.
func unknownFrom(start string, trs []healthmodels.Transition, since, from time.Time) (string, []healthmodels.Transition, string) {
	if !since.After(from) {
		return "Unknown", nil, "Unknown"
	}
	prev := start
	var kept []healthmodels.Transition
	for _, t := range trs {
		if t.OccurredAt.Before(since) {
			kept = append(kept, t)
			prev = t.NewState
		}
	}
	if prev != "Unknown" {
		kept = append(kept, healthmodels.Transition{OccurredAt: since, PreviousState: prev, NewState: "Unknown", Reason: "The nested entity can't be read"})
	}
	return start, kept, "Unknown"
}

// externalHistory is the nested signal's history of a nested model of another source: the changes of its root from
// the source's recorded copy, Unknown from when it could not be read. A model that can't be found has none.
func (s *Source) externalHistory(ctx context.Context, m *format.Model, entity string, from, to time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	id, since, r, found := s.externalRoot(ctx, m, entity)
	if !found {
		return nil, healthmodels.Stats{}, nil
	}
	start, trs, _, err := r.RootHistory(ctx, id, from, to)
	if err != nil {
		return nil, healthmodels.Stats{}, err
	}
	if !since.IsZero() && !since.After(to) {
		start, trs, _ = unknownFrom(start, trs, since, from)
	}
	pts := []healthmodels.SignalPoint{{OccurredAt: from, HealthState: start}}
	for _, tr := range trs {
		pts = append(pts, healthmodels.SignalPoint{OccurredAt: tr.OccurredAt, HealthState: tr.NewState})
	}
	return pts, healthmodels.Stats{}, nil
}
