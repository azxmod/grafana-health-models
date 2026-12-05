package operations

import (
	"slices"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// diffOps are the writes that turn the operations as stored (prev) into next, and the function that sets the
// revisions the writes made (the Batch's answer: a revision is the kind's generation, not the old one plus one). The writes are one Batch, one transaction, so a stop never leaves half of it; the order is
// for what reads the tables one by one (a replica's refresh, the start-up read) and sees a state in between (opsKinds):
// the new and changed documents in the kinds' order, the teams' first (a subscription never names a team that has no
// document), then the removed ones in the reverse order, the documents of removed teams last. A reader may so see a
// team document that nothing names, which the next pruning removes, and the load drops subscriptions naming a team with
// no document (Store.loadLocked) in the other direction.
func diffOps(prev, next Ops) ([]state.Op, func(Revs, []int64)) {
	var batch []state.Op
	var bump []func(Revs, []int64)
	for _, k := range opsKinds {
		kind := k.name()
		k.puts(prev, next, func(key string, v any) {
			rev := prev.Rev(kind, key)
			batch = append(batch, state.Op{Kind: kind, Key: key, Rev: rev, Value: v})
			at := len(batch) - 1
			bump = append(bump, func(r Revs, made []int64) {
				if r[kind] == nil {
					r[kind] = map[string]int64{}
				}
				r[kind][key] = made[at]
			})
		})
	}
	for _, k := range slices.Backward(opsKinds) {
		kind := k.name()
		k.removes(prev, next, func(key string) {
			batch = append(batch, state.Op{Kind: kind, Key: key, Rev: prev.Rev(kind, key), Delete: true})
			bump = append(bump, func(r Revs, _ []int64) { delete(r[kind], key) })
		})
	}
	return batch, func(r Revs, made []int64) {
		for _, b := range bump {
			b(r, made)
		}
	}
}
