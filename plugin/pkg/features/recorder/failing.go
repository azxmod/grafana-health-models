package recorder

import (
	"context"
	"maps"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// listKey is the key in Failing of the failure to list the models (no model is read then; its RecorderFailure has List set).
const listKey = ""

func (r *Recorder) failList(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.failed[listKey]
	if f.Since.IsZero() {
		f.Since = r.now()
	}
	f.Rounds, f.Error, f.At, f.Read, f.List = f.Rounds+1, err.Error(), r.now(), true, true
	r.failed[listKey] = f
}

// Failing are the models whose last rounds failed, by model ID (Diagnostics).
func (r *Recorder) Failing() map[string]db.RecorderFailure {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.failed)
}

// readError is a failure to read the model from the source (or to store what was read), as opposed to copying its
// history: the pages show the states as of the last read.
type readError struct{ err error }

func (e *readError) Error() string { return e.err.Error() }
func (e *readError) Unwrap() error { return e.err }

// keepList stores each datasource's model list (the snapshot's model is the datasource's UID) and forgets the
// snapshots of models and datasources no longer in the lists.
func (r *Recorder) keepList(ctx context.Context, list ModelList) error {
	uids := make([]string, 0, len(list.Snapshots))
	for uid, body := range list.Snapshots {
		if err := r.Store.SaveSnapshot(ctx, db.Snapshot{Kind: healthmodels.SnapshotModels, Model: uid, Body: string(body), ReadAt: r.now()}); err != nil {
			return err
		}
		uids = append(uids, uid)
	}
	if !list.Complete {
		return nil
	}
	if err := r.Store.KeepSnapshots(ctx, healthmodels.SnapshotModels, uids); err != nil {
		return err
	}
	// A model that is gone takes its settled reads with its snapshot
	if err := r.Store.ForgetSettledOfGone(ctx, healthmodels.SnapshotModel, list.IDs); err != nil {
		return err
	}
	return r.Store.KeepSnapshots(ctx, healthmodels.SnapshotModel, list.IDs)
}
