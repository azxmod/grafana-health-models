package graph

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// maxParents stops the list at the models a graph can draw above the model without crowding it; maxDependentModels is
// how many models above the alert images' read (Query.Dependents) reads.
const (
	maxParents         = 8
	maxDependentModels = 200
)

// ParentPrefix starts the IDs of the cards of the models above (the graph query's Parents): "~up|<model ID>|<entity>".
// The graph layout puts them in one row on top (graphlayout).
const ParentPrefix = "~up" + healthmodels.PathSeparator

// parent is an entity of another model that nests the model asked for: the model (ID and name), the entity (name,
// title, state) and the entity of the asked model it references ("" for its root).
type parent struct {
	model, modelName, entity, title, state, nestedEntity string
	// commitment is only set for the dependents (Query.Dependents): the model page's parents don't say it
	commitment bool
}

// parentsOf lists the entities of other models that nest the model (the models that use it), from the datasource's
// reference index (Env.RefIndex), which never reads Azure live: a model of a polled source the poll hasn't read yet
// has no references in it. An entity that can't be read is left out.
func (d *Views) parentsOf(ctx context.Context, modelID string) []parent {
	return d.referrers(ctx, modelID, maxParents)
}

// dependentsOf lists who is affected when the entity fails (Query.Dependents): for each entity of another model that
// nests it, an entity above it or the model's root, the commitments of that model that depend on the nesting entity (the
// nesting entity itself when it is one); with no commitment above it, the model's root. The nesting entity is not
// shown otherwise: it is named for what it nests, which says nothing of who is affected. Each card has the entity of
// this model it hangs from as nestedEntity.
//
// Only models of the alerted model's tenant (healthmodels.Model.TenantOf; Default is one tenant) are listed: the image
// goes to a chat channel and carries no name or state of another tenant's models. A model whose tenant isn't known
// isn't listed. Nothing for a commitment or the model's root, whose images show no dependents.
//
// From the stored states only (healthmodels.AsStored), so the alert image's fresh read of the model costs no fresh read of
// the models above: one stored read of the entities and relationships of each model above, at most maxDependentModels
// models (the nearest in the index's order; past them the cards aren't counted). Every card of those models is
// returned, so the image folds a row with its count right and finds the commitments past any card cap.
func (d *Views) dependentsOf(ctx context.Context, modelID, entity string, entities []healthmodels.Entity, rels []healthmodels.Relationship) []parent {
	i := slices.IndexFunc(entities, func(e healthmodels.Entity) bool { return e.Name == entity })
	if i < 0 || entity == rootOf(entities, rels) || healthmodels.IsCommitment(entities[i], healthmodels.ModelName(modelID)) {
		return nil
	}
	ctx = healthmodels.AsStored(ctx)
	listed, err := d.Sources.Models(ctx)
	if err != nil {
		return nil
	}
	tenant := map[string]string{}
	for _, m := range listed {
		tenant[strings.ToLower(m.ID)] = m.TenantOf()
	}
	mine, ok := tenant[strings.ToLower(modelID)]
	if !ok {
		return nil
	}
	above := ancestors(entity, rels)
	above[entity] = true
	type read struct {
		byName   map[string]healthmodels.Entity
		root     string
		rels     []healthmodels.Relationship
		ok       bool
		modelNam string
	}
	models := map[string]read{}
	type card struct{ model, entity, into string }
	added := map[card]bool{}
	var rows []parent
	for _, r := range d.RefIndex(ctx).UsedBy(modelID) {
		if r.Into != "" && !above[r.Into] {
			continue
		}
		if t, known := tenant[strings.ToLower(r.Model)]; !known || t != mine {
			continue
		}
		m, seen := models[r.Model]
		if !seen {
			if len(models) >= maxDependentModels {
				continue
			}
			ents, err1 := d.Sources.Entities(ctx, r.Model)
			rs, err2 := d.Sources.Relationships(ctx, r.Model)
			m = read{byName: map[string]healthmodels.Entity{}, root: rootOf(ents, rs), rels: rs, ok: err1 == nil && err2 == nil, modelNam: healthmodels.ModelName(r.Model)}
			for _, e := range ents {
				m.byName[e.Name] = e
			}
			models[r.Model] = m
		}
		if !m.ok {
			continue
		}
		if _, ok := m.byName[r.Entity]; !ok {
			continue
		}
		// the commitments that depend on the nesting entity, nearest first
		var shown []string
		for _, name := range append([]string{r.Entity}, ancestorsInOrder(r.Entity, m.rels)...) {
			if e, ok := m.byName[name]; ok && healthmodels.IsCommitment(e, m.modelNam) {
				shown = append(shown, name)
			}
		}
		if len(shown) == 0 {
			shown = []string{cmp.Or(m.root, r.Entity)}
		}
		for _, name := range shown {
			if c := (card{r.Model, name, r.Into}); !added[c] {
				added[c] = true
				e := m.byName[name]
				rows = append(rows, parent{r.Model, d.Sources.ModelName(r.Model), e.Name, core.DisplayName(e), cmp.Or(e.Properties.HealthState, "Unknown"), r.Into,
					healthmodels.IsCommitment(e, m.modelNam)})
			}
		}
	}
	return rows
}

// ancestors are the entities above name (the ones that reach it through the relationships).
func ancestors(name string, rels []healthmodels.Relationship) map[string]bool {
	out := map[string]bool{}
	for _, a := range ancestorsInOrder(name, rels) {
		out[a] = true
	}
	return out
}

// ancestorsInOrder are the entities above name, the nearest first.
func ancestorsInOrder(name string, rels []healthmodels.Relationship) []string {
	var order []string
	seen := map[string]bool{name: true}
	for frontier := []string{name}; len(frontier) > 0; {
		var next []string
		for _, f := range frontier {
			for _, r := range rels {
				if p := r.Properties.ParentEntityName; r.Properties.ChildEntityName == f && !seen[p] {
					seen[p] = true
					order = append(order, p)
					next = append(next, p)
				}
			}
		}
		frontier = next
	}
	return order
}

// rootOf is the first entity nothing points to, "" without one.
func rootOf(entities []healthmodels.Entity, rels []healthmodels.Relationship) string {
	child := map[string]bool{}
	for _, r := range rels {
		child[r.Properties.ChildEntityName] = true
	}
	for _, e := range entities {
		if !child[e.Name] {
			return e.Name
		}
	}
	return ""
}

// referrers lists the entities of other models that nest the model (up to max).
func (d *Views) referrers(ctx context.Context, modelID string, max int) []parent {
	var rows []parent
	read := map[string][]healthmodels.Entity{}
	for _, r := range d.RefIndex(ctx).UsedBy(modelID) {
		entities, ok := read[r.Model]
		if !ok {
			entities, _ = d.Sources.Entities(ctx, r.Model)
			read[r.Model] = entities
		}
		for _, e := range entities {
			if e.Name == r.Entity {
				rows = append(rows, parent{r.Model, d.Sources.ModelName(r.Model), e.Name, core.DisplayName(e), cmp.Or(e.Properties.HealthState, "Unknown"), r.Into, false})
			}
		}
		if len(rows) >= max {
			break
		}
	}
	return rows
}

// appendParents adds to the graph a card for each entity of another model that nests this one (kind parent, titled as
// the entity is) and an edge from it to the entity of this model it references, or to its root. A model without a
// root (every entity is somebody's child) gets none.
func appendParents(frames data.Frames, rows []parent, entities []healthmodels.Entity, rels []healthmodels.Relationship) {
	child := map[string]bool{}
	for _, r := range rels {
		child[r.Properties.ChildEntityName] = true
	}
	root := ""
	for _, e := range entities {
		if !child[e.Name] {
			root = e.Name
			break
		}
	}
	if root == "" {
		return
	}
	nodes, edges := frames[0], frames[1]
	added, linked := map[string]bool{}, map[[2]string]bool{}
	for _, p := range rows {
		id := ParentPrefix + p.model + healthmodels.PathSeparator + p.entity
		target := cmp.Or(p.nestedEntity, root)
		if linked[[2]string{id, target}] { // the same card hanging from the same entity twice
			continue
		}
		linked[[2]string{id, target}] = true
		if added[id] { // a card that hangs from several entities: one card, an edge each
			edges.AppendRow(id+"->"+p.nestedEntity, id, target)
			continue
		}
		added[id] = true
		nodes.AppendRow(id, p.title, p.state, "", "", int64(0), int64(0), "", p.commitment, (*float64)(nil), (*float64)(nil), "", "", "", "", "",
			"", "", int64(0), int64(0), p.modelName, p.model, "", KindParent, ParentPrefix+p.model, p.entity, "", "", "", "", "")
		edges.AppendRow(id+"->"+p.nestedEntity, id, target)
	}
}
