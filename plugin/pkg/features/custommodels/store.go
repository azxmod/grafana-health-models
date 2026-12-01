package custommodels

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// errExists is a create-only save of a name that is stored.
var errExists = errors.New("a model of that name is stored")

// put stores the model: a new one, a changed one, or the one that is stored (nothing written). read is the revision the
// caller read (nil: no check); createOnly refuses a name that is stored with another definition (errExists). what is "" when nothing changed.
func (a *API) put(name string, def json.RawMessage, read *int64, createOnly bool, au audit.Auditor) (what string, err error) {
	_, err = a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		old, exists := cur.CustomModels[name]
		same := exists && bytes.Equal(old.Definition, def)
		if createOnly && exists && !same {
			return cur, errExists
		}
		if operations.Stale(cur.Rev(state.KindCustomModel, name), read, func() bool { return same }) {
			return cur, operations.StaleError{Last: old.LastChange}
		}
		if same {
			return cur, nil
		}
		what = "changed"
		if !exists {
			what = "created"
		}
		cur.CustomModels = maps.Clone(cur.CustomModels)
		if cur.CustomModels == nil {
			cur.CustomModels = map[string]operations.CustomModel{}
		}
		cur.CustomModels[name] = operations.CustomModel{Definition: def,
			LastChange: &ownership.Change{By: au.By, At: au.Now.UTC(), What: what}}
		return cur, nil
	})
	return what, err
}

// remove deletes the stored model; found is false when there was none.
func (a *API) remove(name string, read *int64) (found bool, err error) {
	_, err = a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		old, exists := cur.CustomModels[name]
		if !exists {
			return cur, nil
		}
		if operations.Stale(cur.Rev(state.KindCustomModel, name), read, func() bool { return false }) {
			return cur, operations.StaleError{Last: old.LastChange}
		}
		found = true
		cur.CustomModels = maps.Clone(cur.CustomModels)
		delete(cur.CustomModels, name)
		return cur, nil
	})
	return found, err
}
