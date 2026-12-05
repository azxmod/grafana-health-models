package models

import (
	"context"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/audit"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

// keepGoneModels is how long a model entry stays after its model went from the model list.
const keepGoneModels = 30 * 24 * time.Hour

// pruneModelsEvery is how often the model list is read for it (the sync loop runs every minute).
const pruneModelsEvery = 15 * time.Minute

// Prune forgets the entries of models that are gone (deleted, or their source removed): an entry is stamped
// missingSince when its model is first missing from the model list, unstamped when the model is back, and removed 30
// days after the stamp. Only a complete list counts: every source answered, and a model is judged by its own source,
// which must have listed at least one model and left no definition out (the query's check, answered in the frame's
// unjudged: an empty answer is also what a lost permission gives, and an invalid definition is missing from the list).
// A partial or failed read changes nothing.
func (a *API) Prune(ctx context.Context) {
	models := a.Ops.Get().Models
	if a.Lists == nil || len(models) == 0 || time.Since(a.pruned) < pruneModelsEvery {
		return
	}
	a.pruned = time.Now() // the sync loop's only
	check := make([]string, 0, len(models))
	for key := range models {
		check = append(check, key)
	}
	list, err := a.Lists.ModelLists(ctx, map[string]any{"queryType": "modelList", "check": check})
	if err != nil {
		return
	}
	a.ApplyPruning(list, time.Now())
}

// ApplyPruning is one pass over the model list's frames at now.
func (a *API) ApplyPruning(list []frames.Frame, now time.Time) {
	models := dsroute.ReadModelList(list)
	if models.Partial {
		return // policy: any partial answer gives up, a model is only judged gone by a complete list
	}
	there := map[string]bool{}
	for _, id := range models.IDs() {
		there[ids.ModelKey(id)] = true
	}
	if len(there) == 0 {
		return // no model at all reads as a failed read
	}
	var removed []string
	_, err := a.Ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		changed := false
		for key, m := range cur.Models {
			switch {
			case there[key]:
				if m.MissingSince != nil {
					m.MissingSince = nil
					cur.Models[key], changed = m, true
				}
			case models.Unjudged(key):
				// Its source can't say the model is gone: neither stamped nor removed, an existing stamp stays
			case m.MissingSince == nil:
				since := now.UTC()
				m.MissingSince = &since
				cur.Models[key], changed = m, true
			case now.Sub(*m.MissingSince) >= keepGoneModels:
				delete(cur.Models, key)
				removed, changed = append(removed, key), true
			}
		}
		if !changed {
			return cur, operations.ErrNothingChanged
		}
		return cur, nil
	})
	if err != nil {
		return
	}
	for _, key := range removed {
		// Its subscriptions went with the entry (the operations are written first); its mutes, held notifications and
		// windows go now, in the records' own write. A stop in between loses nothing: a model without an entry is
		// silent, so nothing is posted for what is left; a mute with no card is ended by the watcher
		// (Records.OrphanMutes), a held notification is dropped when it stops firing, and an ended window ages out.
		a.Forget(key)
		audit.LogChange(audit.Auditor{By: "system", Now: now}, "model", key, "removed: the model has been missing from the model list for 30 days")
	}
	if len(removed) > 0 {
		a.Kick()
	}
}
