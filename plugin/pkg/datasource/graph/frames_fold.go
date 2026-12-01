package graph

import (
	"cmp"
	"context"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"
)

// face is what a card shows of an entity beside its state: the entity's name, icon, resource type and failing signals.
type face struct {
	title, icon, resourceType, typeIcon, issues, issueState, signalError string
}

// faceOf is the face of e, an entity of modelID that nests nested (zero for none: then its resource type is read too).
func (d *Views) faceOf(modelID string, e healthmodels.Entity, nested core.NestedRef, typeNames resourcetypes.Set) face {
	issues, issueState := signalIssues(&e, nested.Name)
	f := face{title: core.DisplayName(e), icon: core.EntityIcon(e), issueState: issueState, signalError: signalError(&e)}
	f.issues = strings.Join(issues, "\n")
	if nested.ID == "" {
		if _, t := d.Opt().EntityResource(modelID, e); t != "" {
			f.resourceType, f.typeIcon = core.TypeLook(e, t, typeNames)
		}
	}
	return f
}

// pureNesting is whether e, an entity of a model whose entities with a child are in hasChild, nests an entity or the root
// of another model with nothing else of its own (healthmodels.OnlyNests) and no child entity, and is not the model's
// root: an entity foldNested draws as one card with what it nests.
func pureNesting(e healthmodels.Entity, nested core.NestedRef, hasChild map[string]bool, root string) bool {
	return nested.ID != "" && e.Name != root && !hasChild[e.Name] && healthmodels.OnlyNests(e)
}

// childSet is the names of the entities that have a child entity.
func childSet(rels []healthmodels.Relationship) map[string]bool {
	out := map[string]bool{}
	for _, r := range rels {
		out[r.Properties.ParentEntityName] = true
	}
	return out
}

// foldNested draws a nesting entity that has nothing but what it nests (pure: the cards by id, pureNesting) as one card
// with what it nests, so the graph doesn't show the same name twice, one card under the other, and does the same again
// for what that nests in turn (a chain folds to its end). The card stays the nesting entity's: its id, title, state,
// alerts, maintenance, objective and the links above it, which is what everything that reads the graph by entity (an
// alert's ring, a thread, a follow filter, the entity picker) goes by. Its state is the nested entity's anyway, as Azure
// takes it from there. From the nested entity the card takes the face (icon, resource type, failing signals), its
// title as the shows column (the card names itself by it and keeps the nesting entity's own title as the second line,
// when it differs) and its place: the entities below it hang from the card. The nested entity's key is the card's folds
// column (the card's own id for a nested model's root, which has no key of its own: it takes the nesting entity's place).
//
// An entity that is open (an expanded graph) is folded away. One left closed (a nested model past the depth limit, a
// healthy one) is read from its model, from the stored states, once for the query (reads). A model that can't be read
// leaves the card as it is.
func (d *Views) foldNested(ctx context.Context, frames data.Frames, pure map[string]bool, typeNames resourcetypes.Set, reads *modelReads) {
	nodes, edges := frames[0], frames[1]
	col := func(name string) *data.Field { f, _ := nodes.FieldByName(name); return f }
	str := func(name string, i int) string { return col(name).At(i).(string) }
	at := map[string]int{}
	for i := 0; i < nodes.Rows(); i++ {
		at[str("id", i)] = i
	}
	esrc, etgt := edges.Fields[1], edges.Fields[2]
	dropRows, dropEdges := map[int]bool{}, map[int]bool{}
	for i := 0; i < nodes.Rows(); i++ {
		id := str("id", i)
		if !pure[id] || dropRows[i] {
			continue
		}
		shown := str("title", i)
		// the key of the entity the card stands for now: the card's own, then each entity folded into it
		cur := id
		for pure[cur] {
			ref := str("nestedEntity", i)
			t := -1
			for e := 0; e < edges.Rows() && ref != ""; e++ {
				if j, ok := at[etgt.At(e).(string)]; ok && !dropEdges[e] && !dropRows[j] && esrc.At(e).(string) == id &&
					(str("parentKey", j) == cur || str("parentKey", j) == id) && str("name", j) == ref {
					t = j
					dropEdges[e] = true
					break
				}
			}
			if t < 0 {
				break
			}
			tid := str("id", t)
			shown = str("title", t)
			for _, c := range []string{"icon", "resourceType", "typeIcon", "issues", "issueState"} {
				col(c).Set(i, str(c, t))
			}
			// what the folded entity nests in turn is what the card opens now
			if str("nestedModel", t) != "" {
				for _, c := range []string{"nestedModel", "nestedModelName", "nestedEntity"} {
					col(c).Set(i, str(c, t))
				}
			}
			col("signalError").Set(i, cmp.Or(str("signalError", i), str("signalError", t)))
			col("sharedWith").Set(i, cmp.Or(str("sharedWith", i), str("sharedWith", t)))
			col("sharedBy").Set(i, cmp.Or(str("sharedBy", i), str("sharedBy", t)))
			col("folds").Set(i, tid)
			dropRows[t] = true
			for e := 0; e < edges.Rows(); e++ {
				if esrc.At(e).(string) == tid {
					esrc.Set(e, id)
				}
			}
			for j := 0; j < nodes.Rows(); j++ {
				if str("parentKey", j) == tid {
					col("parentKey").Set(j, id)
				}
			}
			cur = tid
		}
		if pure[cur] {
			shown = d.foldClosed(ctx, nodes, i, cur, shown, typeNames, reads)
		}
		if shown != str("title", i) {
			col("shows").Set(i, shown)
		}
	}
	for e := edges.Rows() - 1; e >= 0; e-- {
		if dropEdges[e] {
			edges.DeleteRow(e)
		}
	}
	for i := nodes.Rows() - 1; i >= 0; i-- {
		if dropRows[i] {
			nodes.DeleteRow(i)
		}
	}
}

// foldClosed gives row i, whose pure nesting entity cur (its key) has its nested entity left closed, the face of what it
// nests, read from the nested model, and again for what that nests in turn while it is a pure nesting entity. It returns the
// title of the last entity read, shown when none was.
func (d *Views) foldClosed(ctx context.Context, nodes *data.Frame, i int, cur, shown string, typeNames resourcetypes.Set, reads *modelReads) string {
	col := func(name string) *data.Field { f, _ := nodes.FieldByName(name); return f }
	str := func(name string) string { return col(name).At(i).(string) }
	ctx = healthmodels.AsStored(ctx) // a face is cosmetic: never a live read of its own
	for range healthmodels.NestingDepthMax {
		model, ref := str("nestedModel"), str("nestedEntity")
		m := reads.get(ctx, model)
		if m.err != nil {
			return shown
		}
		target, key := ref, healthmodels.EntityKey(cur, ref)
		if ref == "" || ref == m.root {
			target, key = m.root, cur
		}
		var e *healthmodels.Entity
		for j := range m.entities {
			if m.entities[j].Name == target {
				e = &m.entities[j]
				break
			}
		}
		if e == nil {
			return shown
		}
		nested := d.Opt().NestedModel(model, *e)
		f := d.faceOf(model, *e, nested, typeNames)
		shown, cur = f.title, key
		col("folds").Set(i, key)
		for name, v := range map[string]string{"icon": f.icon, "resourceType": f.resourceType, "typeIcon": f.typeIcon, "issues": f.issues, "issueState": f.issueState} {
			col(name).Set(i, v)
		}
		if !pureNesting(*e, nested, m.hasChild, m.root) {
			return shown
		}
		// the entity nests in turn: the card opens what it nests
		col("nestedModel").Set(i, nested.ID)
		col("nestedModelName").Set(i, nested.Name)
		col("nestedEntity").Set(i, nested.Entity)
	}
	return shown
}
