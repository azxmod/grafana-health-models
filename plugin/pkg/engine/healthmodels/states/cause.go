package states

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Cause names what put the entity of modelID in its state, for an alert's description: its own failing signals; else
// the failing entity it stands for, deepest first, with the entities between ("Baskets, via Gateway"), when it
// nests other entities; else its failing children. Names only, no readings, so the description stays the same
// while the entity's state does. "" when nothing below it fails or the model can't be read.
func Cause(ctx context.Context, x healthmodels.Expander, modelID string, e healthmodels.Entity) string {
	if own := SignalIssues(e); own != "" {
		return own
	}
	entities, err := x.Entities(ctx, modelID)
	if err != nil {
		return ""
	}
	rels, err := x.Relationships(ctx, modelID)
	if err != nil {
		return ""
	}
	if nested, ref := x.NestedModel(modelID, e); nested != "" {
		return nestedCause(ctx, x, nested, ref)
	}
	var names []string
	for _, c := range failingChildren(rels, entities, e.Name) {
		names = append(names, title(c))
	}
	return strings.Join(names, ", ")
}

// nestedCause is the deepest failing entity at or below ref ("": the root) of model, following nesting entities into
// the models they stand for.
func nestedCause(ctx context.Context, x healthmodels.Expander, model, ref string) string {
	var via []string
	var last string
	seen := []string{strings.ToLower(model)}
	for range healthmodels.NestingDepthMax + 1 {
		entities, err := x.Entities(ctx, model)
		if err != nil {
			break
		}
		rels, err := x.Relationships(ctx, model)
		if err != nil {
			break
		}
		cur, ok := byName(entities, cmp.Or(ref, healthmodels.RootEntity(entities, rels, x.ModelName(model))))
		if !ok || !healthmodels.Failing(cur.Properties.HealthState) {
			break
		}
		// A nested model's root takes the place of the nesting entity: it is not named again
		start := cur.Name
		merged := ref == ""
		for range len(entities) {
			kids := failingChildren(rels, entities, cur.Name)
			if len(kids) == 0 {
				break
			}
			if !(merged && cur.Name == start) {
				via = append(via, title(cur))
			}
			cur = kids[0]
		}
		last = title(cur)
		nested, nref := x.NestedModel(model, cur)
		if nested == "" || slices.Contains(seen, strings.ToLower(nested)) {
			break
		}
		via = append(via, last)
		seen = append(seen, strings.ToLower(nested))
		model, ref = nested, nref
	}
	if len(via) > 0 && via[len(via)-1] == last {
		via = via[:len(via)-1]
	}
	switch {
	case last == "":
		return ""
	case len(via) == 0:
		return last
	}
	return last + ", via " + strings.Join(via, " › ")
}

func failingChildren(rels []healthmodels.Relationship, entities []healthmodels.Entity, parent string) []healthmodels.Entity {
	var out []healthmodels.Entity
	for _, r := range rels {
		if r.Properties.ParentEntityName != parent {
			continue
		}
		if c, ok := byName(entities, r.Properties.ChildEntityName); ok && healthmodels.Failing(c.Properties.HealthState) {
			out = append(out, c)
		}
	}
	return out
}

func byName(entities []healthmodels.Entity, name string) (healthmodels.Entity, bool) {
	for _, e := range entities {
		if e.Name == name {
			return e, true
		}
	}
	return healthmodels.Entity{}, false
}

func title(e healthmodels.Entity) string { return cmp.Or(e.Properties.DisplayName, e.Name) }
