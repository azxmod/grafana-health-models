package record

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Views answers the recorder's queries.
type Views struct{ *core.Env }

// New is the views over env.
func New(env *core.Env) *Views { return &Views{env} }

// Handlers are the query types it answers.
func (d *Views) Handlers() map[string]core.Handler {
	return map[string]core.Handler{
		core.QueryTypeRecordModels:   background(d.recordModels),
		core.QueryTypeRecordEntities: background(d.recordEntities),
		core.QueryTypeRecordHistory:  background(d.recordHistory),
	}
}

// background marks the handler's reads as the recorder's (healthmodels.AsBackgroundRead): a source keeps them from
// taking what a page's reads need.
func background(h core.Handler) core.Handler {
	return func(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
		return h(healthmodels.AsBackgroundRead(ctx), q, dq)
	}
}

// The recorder's queries (the app copies a source's history into its database, pkg/features/recorder): what it reads is
// the source's own, never the plugin's record. Only a source that has its history itself (healthmodels.HistoryCopier)
// answers.

// recordModels lists the models of the sources that have history to copy: frame models, field model. A source with a
// poll (healthmodels.Polled) is read itself, never from the snapshots, and the frame snapshot (field body) is the
// list as JSON, which the app stores for the datasource to answer from; it is there only when every source listed.
func (d *Views) recordModels(ctx context.Context, _ core.Query, _ backend.DataQuery) (data.Frames, error) {
	ids := []string{}
	var errs []error
	var polled []healthmodels.Model
	hasPoll := false
	for _, src := range d.Sources {
		if _, ok := src.(healthmodels.HistoryCopier); !ok || !healthmodels.Configured(src) {
			continue
		}
		var models []healthmodels.Model
		var err error
		if p, ok := src.(healthmodels.Polled); ok {
			models, err = p.PollModels(ctx)
			hasPoll = true
			polled = append(polled, models...)
		} else {
			models, err = src.Models(ctx)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, m := range models {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	frames := data.Frames{data.NewFrame("models", data.NewField("model", nil, ids))}
	if len(errs) == 0 && hasPoll {
		if polled == nil {
			polled = []healthmodels.Model{}
		}
		body, err := json.Marshal(polled)
		if err != nil {
			return nil, err
		}
		frames = append(frames, data.NewFrame("snapshot", data.NewField("body", nil, []string{string(body)})))
	}
	return frames, nil
}

// recordEntities is the model's entities with their states (frame entities: entity, displayName, objective, parent,
// state, commitment) and their signals' states (frame signals: entity, signal, state, value, context).
func (d *Views) recordEntities(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	if err := d.copier(q.ModelID); err != nil {
		return nil, err
	}
	var entities []healthmodels.Entity
	var rels []healthmodels.Relationship
	var snapshot *data.Frame
	if src, _ := d.Sources.For(q.ModelID); src != nil {
		if p, ok := src.(healthmodels.Polled); ok {
			// What the poll stores is what the source read now, not what it stored before
			snap, err := p.PollModel(ctx, q.ModelID)
			if err != nil {
				return nil, err
			}
			body, err := json.Marshal(snap)
			if err != nil {
				return nil, err
			}
			entities, rels = snap.Entities, snap.Relationships
			snapshot = data.NewFrame("snapshot", data.NewField("body", nil, []string{string(body)}))
		}
	}
	if snapshot == nil {
		var err error
		if entities, err = d.Sources.Entities(ctx, q.ModelID); err != nil {
			return nil, err
		}
		if rels, err = d.Sources.Relationships(ctx, q.ModelID); err != nil {
			return nil, err
		}
	}
	parent := map[string]string{}
	for _, r := range rels {
		if _, ok := parent[r.Properties.ChildEntityName]; !ok {
			parent[r.Properties.ChildEntityName] = r.Properties.ParentEntityName
		}
	}
	name := d.Sources.ModelName(q.ModelID)
	var ent, display, par, state []string
	var objective []*float64
	var commitment []bool
	var sEnt, sName, sState, sCtx []string
	var sValue []*float64
	for _, e := range entities {
		ent, display, par, state = append(ent, e.Name), append(display, e.Properties.DisplayName), append(par, parent[e.Name]), append(state, e.Properties.HealthState)
		objective, commitment = append(objective, e.Properties.HealthObjective), append(commitment, healthmodels.IsCommitment(e, name))
		for _, s := range e.Properties.SignalGroups.AllSignals() {
			sEnt, sName, sState = append(sEnt, e.Name), append(sName, s.Name), append(sState, s.Status.HealthState)
			sValue, sCtx = append(sValue, s.Status.Value), append(sCtx, s.Status.AdditionalContext)
		}
	}
	frames := data.Frames{
		data.NewFrame("entities", data.NewField("entity", nil, ent), data.NewField("displayName", nil, display), data.NewField("objective", nil, objective),
			data.NewField("parent", nil, par), data.NewField("state", nil, state), data.NewField("commitment", nil, commitment)),
		data.NewFrame("signals", data.NewField("entity", nil, sEnt), data.NewField("signal", nil, sName), data.NewField("state", nil, sState),
			data.NewField("value", nil, sValue), data.NewField("context", nil, sCtx)),
	}
	if snapshot != nil {
		frames = append(frames, snapshot)
	}
	return frames, nil
}

// recordHistory is the entity's history over the time range as the source has it: frame start (field state: the state
// at the range's start) and transitions (time, previous, new, reason); with a signal, frame signal (time, state, value:
// every point of the source's getSignalHistory).
func (d *Views) recordHistory(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	copier, err := d.copierOf(q.ModelID)
	if err != nil {
		return nil, err
	}
	from, to := dq.TimeRange.From, dq.TimeRange.To
	if q.Signal != "" {
		points, _, err := d.Sources.SignalHistory(ctx, q.ModelID, q.Entity, q.Signal, from, to)
		if err != nil {
			return nil, err
		}
		var at []time.Time
		var state []string
		var value []*float64
		for _, p := range points {
			at, state, value = append(at, p.OccurredAt), append(state, p.HealthState), append(value, p.Value)
		}
		return data.Frames{data.NewFrame("signal", data.NewField("time", nil, at), data.NewField("state", nil, state), data.NewField("value", nil, value))}, nil
	}
	start, trs, _, err := copier.SourceEntityHistory(ctx, q.ModelID, q.Entity, from, to)
	if err != nil {
		return nil, err
	}
	var at []time.Time
	var prev, next, reason []string
	for _, t := range trs {
		at, prev, next, reason = append(at, t.OccurredAt), append(prev, t.PreviousState), append(next, t.NewState), append(reason, t.Reason)
	}
	return data.Frames{
		data.NewFrame("start", data.NewField("state", nil, []string{start})),
		data.NewFrame("transitions", data.NewField("time", nil, at), data.NewField("previous", nil, prev), data.NewField("new", nil, next), data.NewField("reason", nil, reason)),
	}, nil
}

func (d *Views) copier(modelID string) error {
	_, err := d.copierOf(modelID)
	return err
}

func (d *Views) copierOf(modelID string) (healthmodels.HistoryCopier, error) {
	src, err := d.Sources.For(modelID)
	if err != nil {
		return nil, err
	}
	c, ok := src.(healthmodels.HistoryCopier)
	if !ok {
		return nil, errors.New("the model's source has no history to copy: it records its own")
	}
	return c, nil
}
