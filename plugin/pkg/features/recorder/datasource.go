package recorder

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// Queries runs the datasource's queries; *grafana.Client is one. A query with a modelId goes to the model's owning
// datasource; the model lists are read from each datasource (Datasources, QueryFramesOn).
type Queries interface {
	QueryFramesBetween(ctx context.Context, query map[string]any, from, to string) ([]frames.Frame, error)
	QueryFramesOn(ctx context.Context, uid string, query map[string]any, from, to string) ([]frames.Frame, error)
	Datasources(ctx context.Context) ([]string, error)
}

// FromDatasource reads through the AzX Health Models datasources' recordModels, recordEntities and recordHistory
// queries: the models of every datasource, each model's entities and history through the datasource that owns it.
type FromDatasource struct{ Q Queries }

var _ Source = FromDatasource{}

func (d FromDatasource) query(ctx context.Context, q map[string]any, from, to time.Time) (map[string]frames.Frame, error) {
	list, err := d.Q.QueryFramesBetween(ctx, q, ms(from), ms(to))
	if err != nil {
		return nil, err
	}
	out := map[string]frames.Frame{}
	for _, f := range list {
		out[f.Name] = f
	}
	return out, nil
}

func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// Models lists the models of every datasource, a model once (the first datasource, in the route's order, that lists
// it), and keeps each datasource's own list. A datasource that fails is left out (the models only it lists are not
// looked at this round); an error when every one fails.
func (d FromDatasource) Models(ctx context.Context) (ModelList, error) {
	uids, err := d.Q.Datasources(ctx)
	if err != nil {
		return ModelList{}, err
	}
	var out ModelList
	var firstErr error
	seen, answered := map[string]bool{}, 0
	for _, uid := range uids {
		list, err := d.Q.QueryFramesOn(ctx, uid, map[string]any{"queryType": "recordModels"}, ms(time.Now().Add(-time.Hour)), ms(time.Now()))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		answered++
		fs := map[string]frames.Frame{}
		for _, f := range list {
			fs[f.Name] = f
		}
		f := fs["models"]
		for i := range f.Cols["model"] {
			if id := f.Str("model", i); !seen[strings.ToLower(id)] {
				seen[strings.ToLower(id)] = true
				out.IDs = append(out.IDs, id)
			}
		}
		if s := snapshotOf(fs); s != nil {
			if out.Snapshots == nil {
				out.Snapshots = map[string][]byte{}
			}
			out.Snapshots[uid] = s
		}
	}
	if answered == 0 {
		if firstErr == nil {
			firstErr = errors.New("no AzX Health Models datasource")
		}
		return ModelList{}, firstErr
	}
	out.Complete = answered == len(uids)
	return out, nil
}

// snapshotOf is the frame snapshot's body: what the source keeps of the read; nil when it keeps none.
func snapshotOf(fs map[string]frames.Frame) []byte {
	f, ok := fs["snapshot"]
	if !ok || len(f.Cols["body"]) == 0 {
		return nil
	}
	return []byte(f.Str("body", 0))
}

func (d FromDatasource) Entities(ctx context.Context, model string) (Listing, error) {
	fs, err := d.query(ctx, map[string]any{"queryType": "recordEntities", "modelId": model}, time.Now().Add(-time.Hour), time.Now())
	if err != nil {
		return Listing{}, err
	}
	ef, sf := fs["entities"], fs["signals"]
	idx := map[string]int{}
	var out []Entity
	for i := range ef.Cols["entity"] {
		e := Entity{ID: ef.Str("entity", i), DisplayName: ef.Str("displayName", i), Objective: float(ef, "objective", i),
			Parent: ef.Str("parent", i), State: ef.Str("state", i), Commitment: ef.Bool("commitment", i)}
		idx[e.ID] = len(out)
		out = append(out, e)
	}
	for i := range sf.Cols["entity"] {
		if k, ok := idx[sf.Str("entity", i)]; ok {
			out[k].Signals = append(out[k].Signals, Signal{Name: sf.Str("signal", i), State: sf.Str("state", i), Value: float(sf, "value", i)})
		}
	}
	return Listing{Entities: out, Snapshot: snapshotOf(fs)}, nil
}

func float(f frames.Frame, col string, i int) *float64 {
	if i < len(f.Cols[col]) {
		if v, ok := f.Cols[col][i].(float64); ok {
			return &v
		}
	}
	return nil
}

func at(f frames.Frame, col string, i int) time.Time {
	if v := float(f, col, i); v != nil {
		return time.UnixMilli(int64(*v)).UTC()
	}
	return time.Time{}
}

func (d FromDatasource) EntityHistory(ctx context.Context, model, entity string, from, to time.Time) (History, error) {
	fs, err := d.query(ctx, map[string]any{"queryType": "recordHistory", "modelId": model, "entity": entity}, from, to)
	if err != nil {
		return History{}, err
	}
	h := History{Start: fs["start"].Str("state", 0)}
	tf := fs["transitions"]
	for i := range tf.Cols["time"] {
		h.Transitions = append(h.Transitions, db.Transition{At: at(tf, "time", i), Previous: tf.Str("previous", i), New: tf.Str("new", i), Reason: tf.Str("reason", i)})
	}
	return h, nil
}

func (d FromDatasource) SignalHistory(ctx context.Context, model, entity, signal string, from, to time.Time) ([]Point, error) {
	fs, err := d.query(ctx, map[string]any{"queryType": "recordHistory", "modelId": model, "entity": entity, "signal": signal}, from, to)
	if err != nil {
		return nil, err
	}
	f := fs["signal"]
	var out []Point
	for i := range f.Cols["time"] {
		out = append(out, Point{At: at(f, "time", i), State: f.Str("state", i), Value: float(f, "value", i)})
	}
	return out, nil
}
