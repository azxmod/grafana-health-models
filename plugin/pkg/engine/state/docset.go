package state

import (
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/state/kinds"
)

// The kinds of documents (the registry is pkg/engine/state/kinds).
const (
	KindModel       = kinds.Model
	KindTeam        = kinds.Team
	KindCatalog     = kinds.Catalog
	KindTenant      = kinds.Tenant
	KindCustomModel = kinds.CustomModel
	KindCard        = kinds.Card
	KindMute        = kinds.Mute
	KindIntent      = kinds.Intent
	KindWindow      = kinds.Window
	KindDelivery    = kinds.Delivery
)

// docSet is the documents in memory, by kind and key.
type docSet map[string]map[string]Doc

func (d docSet) get(kind, key string) (Doc, bool) {
	doc, ok := d[kind][key]
	return doc, ok
}

func (d docSet) list(kind string) []Doc {
	out := make([]Doc, 0, len(d[kind]))
	for _, doc := range d[kind] {
		out = append(out, doc)
	}
	slices.SortFunc(out, func(a, b Doc) int { return strings.Compare(a.Key, b.Key) })
	return out
}

func (d docSet) counts() map[string]int {
	out := map[string]int{}
	for k, m := range d {
		out[k] = len(m)
	}
	return out
}

// apply puts what after made into d.
func (d docSet) apply(changed map[[2]string]*Doc) {
	for id, doc := range changed {
		if doc == nil {
			delete(d[id[0]], id[1])
			continue
		}
		if d[id[0]] == nil {
			d[id[0]] = map[string]Doc{}
		}
		d[id[0]][id[1]] = *doc
	}
}
