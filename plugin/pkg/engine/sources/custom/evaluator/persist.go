package evaluator

import (
	"context"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
)

// What the evaluator hands the Store: the saved current states, the marks that a model was evaluated, and the changes.

// saveStates stores the current states of the ready models where the other instances read them (StateStore).
func (e *Evaluator) saveStates(ctx context.Context, loaded []*format.Model, now time.Time) {
	ss, ok := e.store.(StateStore)
	if !ok {
		return
	}
	// A model removed from the folder leaves its saved states behind: forgotten when the set of models changes
	names := make([]string, 0, len(loaded))
	for _, m := range loaded {
		names = append(names, m.Model.Name)
	}
	if key := strings.Join(names, "\x00"); len(names) > 0 && key != e.keptStates {
		if err := ss.KeepStates(ctx, names); err != nil {
			slog.Warn("Forgetting the saved states of removed custom health models failed; trying again", "error", err)
		} else {
			e.keptStates = key
		}
	}
	for _, m := range loaded {
		name := m.Model.Name
		e.mu.Lock()
		em := e.models[name]
		var st map[string]custom.EntityStatus
		if em != nil && em.ready {
			st = e.statesLocked(em)
		}
		e.mu.Unlock()
		// Saved again when they changed, else every statesRefresh so that the saved time says the evaluator is alive
		if st == nil || (reflect.DeepEqual(st, em.savedStates) && now.Sub(em.savedAt) < statesRefresh) {
			continue
		}
		if err := ss.SaveStates(ctx, name, now, st); err != nil {
			e.mu.Lock()
			if !e.statesFailing {
				slog.Warn("Storing a custom health model's current states failed; the other instances show it Unknown until it works", "model", name, "error", err)
			}
			e.statesFailing = true
			e.mu.Unlock()
			continue
		}
		e.mu.Lock()
		e.statesFailing = false
		em.savedStates, em.savedAt = st, now
		e.mu.Unlock()
	}
}

// markSeen tells the store that the ready models were evaluated, every seenEvery. The mark follows the stored changes
// (a model is ready once its previous states are read, and the first mark comes after the first flush), so a
// restart's gap starts at a time every earlier change is stored for.
func (e *Evaluator) markSeen(ctx context.Context, loaded []*format.Model, now time.Time) {
	for _, m := range loaded {
		name := m.Model.Name
		e.mu.Lock()
		em := e.models[name]
		due := em != nil && em.ready && now.Sub(em.seenAt) >= seenEvery && !e.pendingForLocked(name)
		e.mu.Unlock()
		if !due {
			continue
		}
		parent := map[string]string{}
		for _, r := range m.Relationships {
			if _, ok := parent[r.Properties.ChildEntityName]; !ok {
				parent[r.Properties.ChildEntityName] = r.Properties.ParentEntityName
			}
		}
		infos := make([]EntityInfo, 0, len(m.Entities))
		for _, ent := range m.Entities {
			infos = append(infos, EntityInfo{Name: ent.Name, DisplayName: ent.Properties.DisplayName,
				Objective: ent.Properties.HealthObjective, Parent: parent[ent.Name]})
		}
		if err := e.store.Seen(ctx, name, now, infos); err != nil {
			slog.Warn("Storing when a custom health model was evaluated failed; trying again", "model", name, "error", err)
			continue
		}
		e.mu.Lock()
		em.seenAt = now
		e.mu.Unlock()
	}
}

// pendingFor says whether changes of the model wait to be stored. The mark follows the stored changes, model by model:
// one model whose store keeps failing doesn't hold back the others' marks (a false gap).
func (e *Evaluator) pendingForLocked(model string) bool {
	for _, c := range e.pending {
		if c.Model == model {
			return true
		}
	}
	return false
}

// flush stores the pending changes, oldest first; those that fail stay for the next step.
func (e *Evaluator) flush(ctx context.Context) {
	e.mu.Lock()
	batch := e.pending
	e.pending = nil
	e.mu.Unlock()
	for i, c := range batch {
		if err := e.store.Write(ctx, c); err != nil {
			e.mu.Lock()
			if !e.storeFailing {
				slog.Warn("Storing a custom health model's state change failed; trying again", "model", c.Model, "entity", c.Entity, "error", err)
			}
			e.storeFailing = true
			e.pending = append(append([]Change(nil), batch[i:]...), e.pending...)
			if over := len(e.pending) - maxPending; over > 0 {
				e.pending = e.pending[over:]
			}
			e.mu.Unlock()
			return
		}
	}
	e.mu.Lock()
	e.storeFailing = false
	e.mu.Unlock()
}
