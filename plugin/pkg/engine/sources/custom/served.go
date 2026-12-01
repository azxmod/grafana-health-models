package custom

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// SetEvaluations is where the states and the history come from: the evaluator itself (in the app) or a client of it
// (the datasource). Without it every state is Unknown.
func (s *Source) SetEvaluations(e Evaluations) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evals = e
}

func (s *Source) evaluations() Evaluations {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.evals
}

// states are the model's entity statuses, nil without an evaluator.
func (s *Source) states(ctx context.Context, m *format.Model) (map[string]EntityStatus, error) {
	ev := s.evaluations()
	if ev == nil {
		return nil, nil
	}
	st, err := ev.States(ctx, m.Model.Name)
	if errors.Is(err, ErrNotReady) {
		return nil, nil // Unknown meanwhile
	}
	if err != nil {
		return nil, fmt.Errorf("custom health model %q: the evaluator is not reachable: %w", m.Model.Name, err)
	}
	return st, nil
}

// withStatus is a copy of the entity with the evaluated state and its signals' statuses (the model's own entities
// stay as loaded).
func withStatus(e healthmodels.Entity, states map[string]EntityStatus) healthmodels.Entity {
	st, ok := states[e.Name]
	if e.Properties.Nests != nil {
		e = withNestedModel(withNestedSignal(e, st), st)
	}
	if !ok {
		return e
	}
	if st.State != "" {
		e.Properties.HealthState = st.State
	}
	if g := e.Properties.SignalGroups.Datasources; g != nil {
		signals := append([]healthmodels.Signal(nil), g.Signals...)
		for i := range signals {
			if ss, ok := st.Signals[signals[i].Name]; ok {
				signals[i].Status = ss
			}
		}
		e.Properties.SignalGroups.Datasources = &struct {
			Signals []healthmodels.Signal `json:"signals"`
		}{signals}
	}
	return e
}

var _ healthmodels.AlertsFromStates = (*Source)(nil)

// RaisesAlertsFromStates: FiredAlerts has the Degraded or Unhealthy entities that define an alert for that state.
func (s *Source) RaisesAlertsFromStates() {}

// Alerts are the model's alerts in [from, to], newest first: every change of an entity (entityName "": any) to a
// state it defines an alert for is one, resolved at the entity's next change.
func (s *Source) Alerts(ctx context.Context, modelID, entityName string, from, to time.Time) ([]healthmodels.Alert, error) {
	m, err := s.model(ctx, modelID)
	if err != nil {
		return nil, err
	}
	ev := s.evaluations()
	if ev == nil {
		return nil, nil
	}
	var out []healthmodels.Alert
	for _, e := range m.Entities {
		if entityName != "" && e.Name != entityName {
			continue
		}
		_, trs, _, err := ev.EntityHistory(ctx, m.Model.Name, e.Name, healthmodels.LookBack(s, to), to)
		if err != nil {
			return nil, err
		}
		for i, tr := range trs {
			if healthmodels.AlertFor(e, tr.NewState) == nil {
				continue
			}
			a := alertFor(m, e, tr.NewState, tr.OccurredAt, tr.Reason)
			if i+1 < len(trs) {
				r := trs[i+1].OccurredAt
				a.Resolved, a.Condition = &r, "Resolved"
			}
			if a.Resolved != nil && a.Resolved.Before(from) {
				continue
			}
			out = append(out, a)
		}
	}
	healthmodels.SortAlerts(out)
	return out, nil
}

// FiredAlerts are the alerts still fired: every entity that is in a state it defines an alert for now, raised by the change that
// put it in that state (states.StateAlerts), so a change from Degraded to Unhealthy is a new alert; however
// long ago (since is ignored: an alert that is still open doesn't expire). A model not evaluated yet (after a start), or the models made through the API not known yet,
// fails the read, so the alert rule keeps its alerts instead of resolving them and firing them again.
func (s *Source) FiredAlerts(ctx context.Context, _ time.Time) ([]healthmodels.Alert, error) {
	// Before the models made through the API are known, their alerts are missing and would look resolved: the read fails for
	// a while (the rules keep their state), then the folder's are served (holdFired)
	if err := s.holdFired(ctx); err != nil {
		return nil, err
	}
	ev := s.evaluations()
	if ev == nil {
		return nil, nil
	}
	var out []healthmodels.Alert
	for _, m := range s.Loaded(ctx) {
		statuses, err := ev.States(ctx, m.Model.Name)
		if err != nil {
			return nil, fmt.Errorf("custom health model %q: %w", m.Model.Name, err)
		}
		entities := make([]healthmodels.Entity, len(m.Entities))
		for i, e := range m.Entities {
			entities[i] = withStatus(e, statuses)
		}
		alerts, _ := states.StateAlerts(healthmodels.ModelKindCustom, format.Prefix+m.Model.Name, m.Model, entities,
			func(e healthmodels.Entity) (time.Time, error) { return statuses[e.Name].Changed, nil },
			func(e healthmodels.Entity) string {
				return states.Cause(ctx, causeSource{s}, format.Prefix+m.Model.Name, e)
			})
		out = append(out, alerts...)
	}
	healthmodels.SortAlerts(out)
	return out, nil
}

// causeSource is the source as states.Cause reads it: a nesting entity's model by the entity alone.
type causeSource struct{ *Source }

func (c causeSource) NestedModel(_ string, e healthmodels.Entity) (string, string) {
	return c.Source.NestedModel(e)
}

// alertFor is the alert the change of the entity to state raised: its ID is custom/<model>/alerts/<entity>/<state>/
// <epoch ms> (states.StateAlert).
func alertFor(m *format.Model, e healthmodels.Entity, state string, at time.Time, description string) healthmodels.Alert {
	return states.StateAlert(healthmodels.ModelKindCustom, format.Prefix+m.Model.Name, m.Model, e, state, at, description)
}

// withNestedSignal adds the signal that carries the nested model's state, as Azure's nestedhealthmodel-<GUID>: an
// external signal the model's file doesn't have (the evaluator keeps its status in the entity's signals).
func withNestedSignal(e healthmodels.Entity, st EntityStatus) healthmodels.Entity {
	name := format.NestedSignal(e.Name)
	sig := healthmodels.Signal{Name: name, SignalKind: "External", Status: st.Signals[name]}
	if sig.Status.HealthState == "" {
		sig.Status.HealthState = "Unknown"
	}
	ext := []healthmodels.Signal{sig}
	if g := e.Properties.SignalGroups.External; g != nil {
		ext = append(append([]healthmodels.Signal(nil), g.Signals...), sig)
	}
	e.Properties.SignalGroups.External = &struct {
		Signals []healthmodels.Signal `json:"signals"`
	}{ext}
	return e
}

// nestedHistory is the nested signal's history: the changes of state of the entity that is nested.
func (s *Source) nestedHistory(ctx context.Context, m *format.Model, entity string, from, to time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error) {
	if _, ok := m.External(entity); ok {
		return s.externalHistory(ctx, m, entity, from, to)
	}
	ev := s.evaluations()
	nested, nestedEntity, ok := m.Nested(entity)
	if ev == nil || !ok {
		return nil, healthmodels.Stats{}, nil
	}
	start, trs, _, err := ev.EntityHistory(ctx, nested, nestedEntity, from, to)
	if err != nil {
		return nil, healthmodels.Stats{}, nil // a nested model that isn't there has no history
	}
	pts := []healthmodels.SignalPoint{{OccurredAt: from, HealthState: start}}
	for _, tr := range trs {
		pts = append(pts, healthmodels.SignalPoint{OccurredAt: tr.OccurredAt, HealthState: tr.NewState})
	}
	return pts, healthmodels.Stats{}, nil
}
