package signalchart

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Views answers the signalData query and the signal-query resource.
type Views struct{ *core.Env }

// New is the views over env.
func New(env *core.Env) *Views { return &Views{env} }

// Handlers are the query types it answers.
func (d *Views) Handlers() map[string]core.Handler {
	return map[string]core.Handler{core.QueryTypeSignalData: d.signalData}
}

// SignalQuery is what the entity view's chart per signal runs: the signal's own query on its own datasource, with
// the unit and thresholds the chart draws (Grafana's field config JSON), or the Note saying why there is no chart.
type SignalQuery struct {
	healthmodels.SignalDataQuery
	Title      string          `json:"title"`
	Unit       string          `json:"unit,omitempty"`
	Thresholds json.RawMessage `json:"thresholds,omitempty"`
}

// SignalQuery resolves the signal of an entity to its own query (the signal-query resource). A source that cannot
// express its signals as queries answers with a Note.
func (d *Views) SignalQuery(ctx context.Context, modelID, entity, signal string) (SignalQuery, error) {
	e, err := d.Sources.Entity(ctx, modelID, entity)
	if err != nil {
		return SignalQuery{}, err
	}
	d.WithDefinitions(ctx, modelID, e)
	s := e.Properties.SignalGroups.FindSignal(signal)
	if s == nil {
		return SignalQuery{}, fmt.Errorf("entity %q has no signal %q", entity, signal)
	}
	out := SignalQuery{Title: s.DisplayName, Unit: healthmodels.GrafanaUnit(s.DataUnit)}
	if out.Title == "" {
		out.Title = s.Name
	}
	out.Thresholds, _ = json.Marshal(core.SignalThresholds(s))
	q, err := d.Opt().DataQuery(ctx, modelID, *e, *s)
	if core.IsNotSupported(err) {
		out.Note = "not charted: this model's source has no signal queries"
		return out, nil
	}
	if err != nil {
		return SignalQuery{}, err
	}
	out.SignalDataQuery = q
	return out, nil
}

// signalData answers the signalData query type for a source that reads the data itself: one frame, time and value,
// with the signal's unit and thresholds.
func (d *Views) signalData(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	d.WithDefinitions(ctx, q.ModelID, e)
	s := e.Properties.SignalGroups.FindSignal(q.Signal)
	if s == nil {
		return nil, fmt.Errorf("entity %q has no signal %q", q.Entity, q.Signal)
	}
	series, err := d.Opt().SignalData(ctx, q.ModelID, *e, *s, dq.TimeRange.From, dq.TimeRange.To, dq.Interval)
	var notCharted healthmodels.NotChartedError
	if errors.As(err, &notCharted) {
		return data.Frames{noteFrame(q.Signal, notCharted.Note, dq.TimeRange.From)}, nil
	}
	if err != nil {
		return nil, err
	}
	return data.Frames{signalDataFrame(*s, series)}, nil
}

// signalDataFrame is a signal's series with its unit, thresholds and name.
func signalDataFrame(s healthmodels.Signal, series healthmodels.SignalSeries) *data.Frame {
	times := series.Times
	if times == nil {
		times = []time.Time{}
	}
	values := series.Values
	if values == nil {
		values = []float64{}
	}
	name := cmp.Or(s.DisplayName, s.Name)
	if series.Per != "" {
		name += " (" + series.Per + ")"
	}
	cfg := &data.FieldConfig{DisplayNameFromDS: name, Unit: healthmodels.GrafanaUnit(s.DataUnit),
		Thresholds: core.SignalThresholds(&s), Color: map[string]any{"mode": "thresholds"}}
	// A point the source couldn't read is NaN: a gap in the line, not a zero
	gaps := false
	for _, v := range values {
		gaps = gaps || math.IsNaN(v)
	}
	if gaps {
		ptrs := make([]*float64, len(values))
		for i := range values {
			if !math.IsNaN(values[i]) {
				ptrs[i] = &values[i]
			}
		}
		return withInfo(data.NewFrame(s.Name, data.NewField("Time", nil, times), data.NewField("Value", nil, ptrs).SetConfig(cfg)), series.Info)
	}
	return withInfo(data.NewFrame(s.Name, data.NewField("Time", nil, times), data.NewField("Value", nil, values).SetConfig(cfg)), series.Info)
}

// withInfo puts info on the frame as a notice (the panel's info icon), when there is one.
func withInfo(f *data.Frame, info string) *data.Frame {
	if info != "" {
		f.Meta = &data.FrameMeta{Notices: []data.Notice{{Severity: data.NoticeSeverityInfo, Text: info}}}
	}
	return f
}

// noteFrame is the answer for a signal with no chart: a series with no value, named by the note, so the panel's
// legend reads it ("not charted: …"), and the note as a notice too. Grafana shows no text of a frame's own for an
// empty panel, and an empty frame draws an empty axis.
func noteFrame(name, note string, at time.Time) *data.Frame {
	cfg := &data.FieldConfig{DisplayNameFromDS: note}
	f := data.NewFrame(name, data.NewField("Time", nil, []time.Time{at}), data.NewField("Value", nil, []*float64{nil}).SetConfig(cfg))
	f.Meta = &data.FrameMeta{Notices: []data.Notice{{Severity: data.NoticeSeverityInfo, Text: note}}}
	return f
}
