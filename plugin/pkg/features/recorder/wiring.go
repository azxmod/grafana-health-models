package recorder

import (
	"context"
	"encoding/json"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/platform/dsroute"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

// NewForApp is the recorder that copies the history of the sources that keep their own (Azure) into the database; the
// app runs it while the instance holds the state. nil without Grafana access (it reads through the datasource).
// database is the handle taken at each call: it may still be opening.
func NewForApp(client *grafana.Client, router *dsroute.Router, database func() (*db.DB, error), retention time.Duration) *Recorder {
	if client == nil || router == nil {
		return nil
	}
	return New(FromDatasource{Q: routed{client, router}}, LazyStore{H: database}, func() time.Duration { return retention })
}

// StoredModels is what the poll stored of the models a datasource listed (the router's seed after a restart): their IDs,
// nil when none is stored or the database can't say.
func StoredModels(database func() (*db.DB, error)) func(ctx context.Context, uid string) []string {
	return func(ctx context.Context, uid string) []string {
		d, err := database()
		if err != nil {
			return nil
		}
		s, ok, err := d.Snapshot(ctx, healthmodels.SnapshotModels, uid)
		if err != nil || !ok {
			return nil
		}
		var models []healthmodels.Model
		if json.Unmarshal([]byte(s.Body), &models) != nil {
			return nil
		}
		out := make([]string, 0, len(models))
		for _, m := range models {
			out = append(out, m.ID)
		}
		return out
	}
}

// routed is the queries of the app's client, with the datasources the router lists.
type routed struct {
	*grafana.Client
	r *dsroute.Router
}

func (q routed) Datasources(ctx context.Context) ([]string, error) {
	ds, err := q.r.Datasources(ctx)
	uids := make([]string, len(ds))
	for i, d := range ds {
		uids[i] = d.UID
	}
	return uids, err
}

// LazyStore is the database as the recorder uses it, taken at each call: it may still be opening.
type LazyStore struct{ H func() (*db.DB, error) }

var _ Store = LazyStore{}

func (s LazyStore) Entities(ctx context.Context, model string) (map[string]db.Entity, error) {
	d, err := s.H()
	if err != nil {
		return nil, err
	}
	return d.Entities(ctx, model)
}

func (s LazyStore) LastStates(ctx context.Context, model string) (map[string]db.Transition, error) {
	d, err := s.H()
	if err != nil {
		return nil, err
	}
	return d.LastStates(ctx, model)
}

func (s LazyStore) LastSignalStates(ctx context.Context, model string) (map[string]map[string]db.SignalPoint, error) {
	d, err := s.H()
	if err != nil {
		return nil, err
	}
	return d.LastSignalStates(ctx, model)
}

func (s LazyStore) LastSignalPoint(ctx context.Context, model, entity, signal string, t time.Time) (db.SignalPoint, bool, error) {
	d, err := s.H()
	if err != nil {
		return db.SignalPoint{}, false, err
	}
	return d.LastSignalPoint(ctx, model, entity, signal, t)
}

func (s LazyStore) RecordTransitions(ctx context.Context, ts []db.Transition) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.RecordTransitions(ctx, ts)
}

func (s LazyStore) RecordSignalPoints(ctx context.Context, ps []db.SignalPoint) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.RecordSignalPoints(ctx, ps)
}

func (s LazyStore) SeenEntities(ctx context.Context, es []db.Entity) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.SeenEntities(ctx, es)
}

func (s LazyStore) Prune(ctx context.Context, before time.Time) (int64, error) {
	d, err := s.H()
	if err != nil {
		return 0, err
	}
	return d.Prune(ctx, before)
}

func (s LazyStore) SaveSnapshot(ctx context.Context, sn db.Snapshot) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.SaveSnapshot(ctx, sn)
}

func (s LazyStore) ForgetSettledOfGone(ctx context.Context, kind string, keep []string) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.ForgetSettledOfGone(ctx, kind, keep)
}

func (s LazyStore) KeepSnapshots(ctx context.Context, kind string, keep []string) error {
	d, err := s.H()
	if err != nil {
		return err
	}
	return d.KeepSnapshots(ctx, kind, keep)
}
