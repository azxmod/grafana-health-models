package dsroute

import (
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// Order is the datasources' UIDs in the order that decides a model's owner: the provisioned one first, then by UID.
func Order(uids []string) []string {
	out := slices.Clone(uids)
	slices.SortFunc(out, orderOf)
	return out
}

func orderOf(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == ids.DatasourceUID:
		return -1
	case b == ids.DatasourceUID:
		return 1
	}
	return strings.Compare(a, b)
}

// Routes says which datasource owns each model: the first of the datasources, in Order, whose model list has it. It
// depends on the lists and the UIDs only (never on health, time or the process), so every restart, and every
// instance, draws the same routes from the same lists.
type Routes struct{ owner map[string]string }

// NewRoutes is the routes of the datasources' model lists (the model IDs by datasource UID; a datasource that couldn't be
// read has none and owns nothing).
func NewRoutes(lists map[string][]string) Routes {
	uids := make([]string, 0, len(lists))
	for uid := range lists {
		uids = append(uids, uid)
	}
	r := Routes{owner: map[string]string{}}
	for _, uid := range Order(uids) {
		for _, id := range lists[uid] {
			if _, taken := r.owner[routeKey(id)]; !taken {
				r.owner[routeKey(id)] = uid
			}
		}
	}
	return r
}

// Owner is the UID of the datasource that owns the model; false when none lists it.
func (r Routes) Owner(modelID string) (string, bool) {
	uid, ok := r.owner[routeKey(modelID)]
	return uid, ok
}

// OwnedBy are the models the datasource owns, as route keys (lower case).
func (r Routes) OwnedBy(uid string) []string {
	var out []string
	for id, owner := range r.owner {
		if owner == uid {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// routeKey: model IDs are told apart without regard to case, as ARM does.
func routeKey(id string) string { return strings.ToLower(strings.TrimSpace(id)) }
