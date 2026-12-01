package references

import (
	"context"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Ref is one reference: the entity of a model that nests another model.
type Ref struct {
	Model  string // the referencing model's ID
	Entity string // its entity that nests
	Into   string // the entity of the referenced model it takes its state from, "" for the root
}

// Referrer is one model that references another, with the entities that do.
type Referrer struct {
	Model    string   `json:"model"`
	Name     string   `json:"name"`
	Entities []string `json:"entities"`
}

// Index is every reference found among a datasource's models. The zero value and nil know nothing.
type Index struct {
	by       map[string][]Ref // by lower-case referenced model ID, in the order the models were read
	names    map[string]string
	complete bool
}

// entitiesOf reads the model's entities without a live read and without states: a source with a snapshot reader from
// its snapshot, a polled one only once the poll has read the model, any other (custom) from its definition.
func entitiesOf(ctx context.Context, src healthmodels.Source, id string) ([]healthmodels.Entity, bool) {
	if r, ok := src.(healthmodels.SnapshotReader); ok {
		entities, _, read := r.SnapshotEntities(ctx, id)
		return entities, read
	}
	if p, ok := src.(healthmodels.Polled); ok {
		if _, read := p.ReadAt(ctx, id); !read {
			return nil, false
		}
	}
	var entities []healthmodels.Entity
	var err error
	if d, ok := src.(healthmodels.DefinitionReader); ok {
		entities, err = d.DefinitionEntities(ctx, id)
	} else {
		entities, err = src.Entities(ctx, id)
	}
	return entities, err == nil
}

// Build reads the references of every model the sources list. It is complete when every listed model could be read (a
// polled model with no snapshot yet, or one whose entities fail, makes it not) and no listing left something out.
func Build(ctx context.Context, srcs healthmodels.Sources) *Index {
	list, listings, _ := srcs.List(ctx)
	return BuildFrom(ctx, srcs, Listed{list, listings})
}

// BuildFrom is Build over a listing the caller already has (Sources.List). A listing leaves something unknown when a
// source that can nest the models of other sources (healthmodels.NestsOtherSources: custom models) failed to list, or
// has definitions it couldn't load (Invalid): its references are missing, so the models they point at must not be
// claimed main. A source that only nests its own models (Azure) and failed to list has none of them in the list to be
// read or shown, so it leaves nothing unknown among the models there are.
func BuildFrom(ctx context.Context, srcs healthmodels.Sources, l Listed) *Index {
	list := l.Models
	x := &Index{by: map[string][]Ref{}, names: map[string]string{}, complete: true}
	for i, lg := range l.Listings {
		_, other := srcs[i].(healthmodels.NestsOtherSources)
		if lg.Invalid > 0 || (lg.Err != nil && other) {
			x.complete = false
		}
	}
	owner := map[string]int{} // lower-case model ID to the index of the source that owns it
	for _, m := range list {
		x.names[strings.ToLower(m.ID)] = m.Name
		for i, src := range srcs {
			if src.Owns(m.ID) {
				owner[strings.ToLower(m.ID)] = i
				break
			}
		}
	}
	for _, m := range list {
		oi, ok := owner[strings.ToLower(m.ID)]
		if !ok {
			x.complete = false
			continue
		}
		src := srcs[oi]
		n, ok := src.(healthmodels.Nester)
		if !ok {
			continue
		}
		entities, read := entitiesOf(ctx, src, m.ID)
		if !read {
			x.complete = false
			continue
		}
		for _, e := range entities {
			id, into := n.NestedModel(e)
			if id == "" {
				id = nestedByName(srcs, list, owner, e)
			}
			if id == "" || strings.EqualFold(id, m.ID) {
				continue
			}
			key := strings.ToLower(id)
			x.by[key] = append(x.by[key], Ref{Model: m.ID, Entity: e.Name, Into: into})
		}
	}
	return x
}

// nestedByName is the ID of the model of another source that an entity nests by name (a custom entity's nests: source
// and model, whose ID the evaluator fills in only when it serves the entity): the one model of that source with the
// name, whatever the case. "" when the source isn't there or didn't list it, no model has the name, or more than one
// has (the evaluator calls that ambiguous too).
func nestedByName(srcs healthmodels.Sources, list []healthmodels.Model, owner map[string]int, e healthmodels.Entity) string {
	n := e.Properties.Nests
	if n == nil || n.Source == "" {
		return ""
	}
	if n.ModelID != "" {
		return n.ModelID
	}
	si := -1
	for i := range srcs {
		if srcs.Key(i) == n.Source {
			si = i
			break
		}
	}
	if si < 0 || n.Name == "" {
		return ""
	}
	found := ""
	for _, m := range list {
		if oi, ok := owner[strings.ToLower(m.ID)]; !ok || oi != si || !strings.EqualFold(m.Name, n.Name) {
			continue
		}
		if found != "" && !strings.EqualFold(found, m.ID) {
			return ""
		}
		found = m.ID
	}
	return found
}

// Complete says every model was read, so a model without references is known to have none.
func (x *Index) Complete() bool { return x != nil && x.complete }

// UsedBy is the references to the model, one per nesting entity, in the order the models were read.
func (x *Index) UsedBy(modelID string) []Ref {
	if x == nil {
		return nil
	}
	return x.by[strings.ToLower(modelID)]
}

// Referrers are the distinct models that reference the model, with their entities, in the order they were read.
func (x *Index) Referrers(modelID string) []Referrer {
	var out []Referrer
	for _, r := range x.UsedBy(modelID) {
		i := slices.IndexFunc(out, func(o Referrer) bool { return o.Model == r.Model })
		if i < 0 {
			out = append(out, Referrer{Model: r.Model, Name: x.names[strings.ToLower(r.Model)]})
			i = len(out) - 1
		}
		out[i].Entities = append(out[i].Entities, r.Entity)
	}
	return out
}

// Count is how many distinct models reference the model.
func (x *Index) Count(modelID string) int { return len(x.Referrers(modelID)) }

// Main says no other model references it, which only a complete index can say.
func (x *Index) Main(modelID string) bool { return x.Complete() && x.Count(modelID) == 0 }

// Shared says two or more models reference it.
func (x *Index) Shared(modelID string) bool { return x.Count(modelID) >= 2 }
