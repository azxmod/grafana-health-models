package operations

import (
	"maps"
	"reflect"
	"slices"

	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// A kind of the operations is one entry in opsKinds: where its documents sit in Ops, in what order a change writes
// them. Reading the documents, cloning the maps for a change and working out the writes of a change all iterate that
// list, so a new kind is its type, its field in Ops and one line here (and its state kind: pkg/engine/state/kinds).

// opsKind is what a kind of the operations does, whatever the type of its documents.
type opsKind interface {
	// name is the state's kind of its documents
	name() string
	// read decodes the documents into a new map of the kind in o, and their revisions into o.revs (which the caller
	// made new): a document that can't be decoded is left out
	read(o *Ops, docs []state.Doc)
	// clone gives o its own copy of the kind's map, which a change may modify
	clone(o *Ops)
	// puts calls put for each document of next that is new or differs from prev, in key order
	puts(prev, next Ops, put func(key string, v any))
	// removes calls remove for each document of prev that next no longer has, in key order
	removes(prev, next Ops, remove func(key string))
}

// field is a kind of the operations whose documents are the T in a map of Ops.
type field[T any] struct {
	kind string
	m    func(*Ops) *map[string]T
}

func (f field[T]) name() string { return f.kind }

func (f field[T]) read(o *Ops, docs []state.Doc) {
	out := make(map[string]T, len(docs))
	revs := make(map[string]int64, len(docs))
	for _, d := range docs {
		var v T
		err := d.Decode(&v)
		out[d.Key] = v
		if err != nil {
			log.DefaultLogger.Warn("Reading a document of the operations failed; leaving it out", "kind", f.kind, "key", d.Key, "error", err)
			continue
		}
		revs[d.Key] = d.Rev
	}
	*f.m(o) = out
	o.revs[f.kind] = revs
}

func (f field[T]) clone(o *Ops) { *f.m(o) = maps.Clone(*f.m(o)) }

func (f field[T]) puts(prev, next Ops, put func(key string, v any)) {
	p, n := *f.m(&prev), *f.m(&next)
	for _, key := range slices.Sorted(maps.Keys(n)) {
		if old, there := p[key]; !there || !reflect.DeepEqual(old, n[key]) {
			put(key, n[key])
		}
	}
}

func (f field[T]) removes(prev, next Ops, remove func(key string)) {
	p, n := *f.m(&prev), *f.m(&next)
	for _, key := range slices.Sorted(maps.Keys(p)) {
		if _, there := n[key]; !there {
			remove(key)
		}
	}
}

// opsKinds are the kinds in rank order: a change's Batch (one transaction) lists the new and changed documents in this
// order (the teams first, so a subscription never names a team that has no document), then the removed ones in the
// reverse order (the models that name a removed team first, its document last). The order matters only to what reads
// the kinds' tables separately and may see a state in between.
var opsKinds = []opsKind{
	field[Team]{state.KindTeam, func(o *Ops) *map[string]Team { return &o.Teams }},
	field[Catalog]{state.KindCatalog, func(o *Ops) *map[string]Catalog { return &o.Catalogs }},
	field[Tenant]{state.KindTenant, func(o *Ops) *map[string]Tenant { return &o.Tenants }},
	field[CustomModel]{state.KindCustomModel, func(o *Ops) *map[string]CustomModel { return &o.CustomModels }},
	field[Model]{state.KindModel, func(o *Ops) *map[string]Model { return &o.Models }},
}
