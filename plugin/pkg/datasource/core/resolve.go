package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// ErrMixedModels is the error of a query whose Entities are in more than one model, or mix path ids with plain names.
var ErrMixedModels = errors.New("entities from more than one model")

// ResolveEntity is the model and entity name an entity id stands for: a key of an expanded graph
// (healthmodels.ResolveKey) is followed through the nesting entities, each of the model before it, reading the key against
// their entity names; a plain name is the entity of the model asked for (an entity of it may hold the key's separator). An
// error says why an id leads nowhere: no such nesting entity, a nesting entity that nests no model, or the key of a
// "+N more" card.
func (d *Env) ResolveEntity(ctx context.Context, modelID, id string) (model, entity string, err error) {
	var lastErr error
	listed := map[string]map[string]healthmodels.Entity{}
	look := func(model, name string) (bool, string) {
		byName, ok := listed[model]
		if !ok {
			entities, err := d.Sources.Entities(ctx, model)
			if err != nil {
				lastErr = err
			}
			byName = make(map[string]healthmodels.Entity, len(entities))
			for _, e := range entities {
				byName[e.Name] = e
			}
			listed[model] = byName
		}
		e, ok := byName[name]
		if !ok {
			return false, ""
		}
		return true, d.Opt().NestedModel(model, e).ID
	}
	// A source that lists from a snapshot (Azure's poll) may not have a nesting entity added since: it is read itself
	fresh := func(model, name string) (bool, string) {
		live, err := d.Sources.Entity(ctx, model, name)
		if err != nil || live == nil {
			return false, ""
		}
		return true, d.Opt().NestedModel(model, *live).ID
	}
	model, entity, ok := healthmodels.ResolveKey(modelID, id, look, fresh)
	switch {
	case ok:
		return model, entity, nil
	case healthmodels.IsMoreKey(id):
		return "", "", fmt.Errorf("%q is a +N more card, not an entity", id)
	case lastErr != nil:
		return "", "", fmt.Errorf("resolving %q: %w", id, lastErr)
	}
	return "", "", fmt.Errorf("resolving %q: no entity of it nests a model", id)
}

// ResolvePaths makes a query about a nested entity a query about that model: Entity (a path id) becomes the entity's
// name and ModelID the nested model's, so every view answers for it; Entities (daily status) likewise, when all of
// them are path ids to one model or all plain names (an error otherwise: ErrMixedModels). ViaModel is the model the
// query was asked in, set when it moved.
func (d *Env) ResolvePaths(ctx context.Context, q Query) (Query, error) {
	asked := q.ModelID
	if strings.Contains(q.Entity, healthmodels.PathSeparator) {
		var err error
		if q.ModelID, q.Entity, err = d.ResolveEntity(ctx, q.ModelID, q.Entity); err != nil {
			return q, err
		}
	}
	// Entities (daily status) must all be in one model: the model they are in is the query's
	if slices.ContainsFunc(q.Entities, func(id string) bool { return strings.Contains(id, healthmodels.PathSeparator) }) {
		names := make([]string, len(q.Entities))
		model := ""
		for i, id := range q.Entities {
			m, name, err := d.ResolveEntity(ctx, asked, id)
			if err != nil {
				return q, err
			}
			if model != "" && m != model {
				return q, fmt.Errorf("%w: plain names and paths are mixed", ErrMixedModels)
			}
			model, names[i] = m, name
		}
		q.ModelID, q.Entities = model, names
	}
	if q.ModelID != asked {
		q.ViaModel = asked
	}
	return q, nil
}
