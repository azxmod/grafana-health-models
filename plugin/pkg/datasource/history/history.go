package history

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

func (d *Views) signalHistory(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	agg, err := states.ParseAggregation(q.Aggregation)
	if err != nil {
		return nil, err
	}
	from, to := dq.TimeRange.From, dq.TimeRange.To
	points, stats, err := d.Sources.SignalHistory(ctx, q.ModelID, q.Entity, q.Signal, from, to)
	if err != nil {
		return nil, err
	}
	// The signal's unit and thresholds are a nice-to-have; the history is shown without them if the entity can't be read.
	var signal *healthmodels.Signal
	var explore func(healthmodels.Signal) (string, string)
	if e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity); err == nil {
		if explore = d.Explore(ctx, q.ModelID, e, dq); explore != nil {
			d.WithDefinitions(ctx, q.ModelID, e)
		}
		signal = e.Properties.SignalGroups.FindSignal(q.Signal)
		if signal != nil {
			if name, ok := healthmodels.NestedSignalName(*signal, d.Opt().NestedModel(q.ModelID, *e).Name); ok {
				signal.DisplayName = name
			}
		}
	}
	bucket := states.BucketSize(from, to, dq.Interval, dq.MaxDataPoints, len(points))
	return data.Frames{signalHistoryFrame(q, signal, states.Downsample(points, bucket, agg), stats, bucket, from, explore)}, nil
}

// entityTimeline returns the entity's state and then each signal's state as separate frames, so a
// state timeline shows the entity with its signals below it, like the portal's History timeline.
func (d *Views) entityTimeline(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	from, to := dq.TimeRange.From, dq.TimeRange.To
	startState, transitions, endState, err := d.Sources.EntityHistory(ctx, q.ModelID, q.Entity, from, to)
	if err != nil {
		return nil, err
	}
	end := to
	if now := time.Now(); end.After(now) {
		end = now
	}
	entityFrame := entityHistoryFrame(core.DisplayName(*e), from, end, startState, transitions, endState)

	d.WithDefinitions(ctx, q.ModelID, e)
	var rows []signalRow
	nested := d.Opt().NestedModel(q.ModelID, *e)
	nestedLabel := d.nestedLabel(ctx, nested)
	for _, s := range e.Properties.SignalGroups.AllSignals() {
		row := signalRow{name: s.Name, label: cmp.Or(s.DisplayName, s.Name)}
		if name, ok := healthmodels.NestedSignalName(s, nestedLabel); ok {
			row.label, row.icon = name, nestedSignalIcon
		}
		rows = append(rows, row)
	}
	if rh := e.Properties.SignalGroups.ResourceHealthSignal(); rh != nil && rh.SignalName != "" {
		rows = append(rows, signalRow{name: rh.SignalName, label: "Resource health"})
	}
	histories, notice, err := d.signalHistories(ctx, q, dq, rows, states.AggLast)
	if err != nil {
		return nil, err
	}
	entityFrame.Meta = notice
	timelineRow(withEntityLabel(entityFrame, q.Entity), "entity", core.EntityIcon(*e))
	d.nestedRow(ctx, q.ModelID, entityFrame, *e)
	var signalFrames data.Frames
	var series [][]healthmodels.SignalPoint
	for i, points := range histories {
		if len(points) == 0 {
			continue
		}
		// The first point usually lands a few minutes after the range start (the signal's evaluation
		// interval); start it at the range start so the row doesn't begin with a gap.
		if gap := points[0].OccurredAt.Sub(from); gap > 0 && gap <= signalStartSnap {
			points[0].OccurredAt = from
		}
		sig := e.Properties.SignalGroups.FindSignal(rows[i].name)
		vf := signalValueFrame(rows[i].label, points, sig)
		d.withLive(ctx, q.ModelID, *e, sig, vf)
		sf := timelineRow(withEntityLabel(vf, q.Entity), "signal", rows[i].icon)
		if rows[i].icon == nestedSignalIcon {
			d.markNested(ctx, sf, nested)
		}
		signalFrames = append(signalFrames, sf)
		series = append(series, points)
	}
	frames := data.Frames{entityFrame}
	if len(series) > 0 {
		// Like the portal's "Signals" row: the worst state of all signals at each moment.
		frames = append(frames, timelineRow(withEntityLabel(signalStateFrame("Signals", states.WorstOf(series)), q.Entity), "signals", ""))
	}
	frames = append(frames, signalFrames...)

	// Then, like the portal's "Dependencies" row, the child entities rolled up and each child.
	children, err := d.Children(ctx, q)
	if err != nil {
		return nil, err
	}
	childSeries, failed, err := d.childHistories(ctx, q, children, from, end)
	if err != nil {
		return nil, err
	}
	var known [][]healthmodels.SignalPoint
	for _, s := range childSeries {
		if s != nil {
			known = append(known, s)
		}
	}
	rollUp := "WorstOf"
	if dep := e.Properties.SignalGroups.Dependencies; dep != nil && dep.AggregationType != "" {
		rollUp = dep.AggregationType
	}
	// MinHealthy and MaxNotHealthy count the children against thresholds (a count or a percentage);
	// only the children are shown for those.
	switch {
	case len(known) == 0:
	case rollUp == "WorstOf":
		frames = append(frames, timelineRow(withEntityLabel(stepFrame("Dependencies", states.WorstOf(known), end), q.Entity), "dependencies", ""))
	case rollUp == "BestOf":
		frames = append(frames, timelineRow(withEntityLabel(stepFrame("Dependencies", states.BestOf(known), end), q.Entity), "dependencies", ""))
	}
	for i, s := range childSeries {
		if s != nil {
			frames = append(frames, d.nestedRow(ctx, q.ModelID, timelineRow(withEntityLabel(stepFrame(core.DisplayName(children[i]), s, end), children[i].Name), "child", core.EntityIcon(children[i])), children[i]))
		}
	}
	if len(failed) > 0 {
		if entityFrame.Meta == nil {
			entityFrame.Meta = &data.FrameMeta{}
		}
		entityFrame.Meta.Notices = append(entityFrame.Meta.Notices, data.Notice{Severity: data.NoticeSeverityWarning,
			Text: fmt.Sprintf("History could not be read for: %v", failed)})
	}
	return frames, nil
}

// withEntityLabel puts the row's entity ID on the State field as the label entity, which a data link of a native
// panel reads as ${__field.labels.entity} (it can't read meta.custom). The entity's own rows (its signals,
// "Signals", "Dependencies") carry its ID too, so one link serves every row.
func withEntityLabel(f *data.Frame, id string) *data.Frame {
	for _, field := range f.Fields {
		if field.Name == "State" {
			field.Labels = data.Labels{"entity": id}
		}
	}
	return f
}

// timelineRow marks a frame's place in the entity's timeline (meta.custom, next to what's already there), for the
// entity drawer's tree like the portal's: the entity, then the groups "signals" and "dependencies" with their
// "signal" and "child" rows. icon is an entity's icon.iconName, or HealthModel for a nested model's signal.
func timelineRow(f *data.Frame, kind, icon string) *data.Frame {
	if f.Meta == nil {
		f.Meta = &data.FrameMeta{}
	}
	custom, _ := f.Meta.Custom.(map[string]any)
	if custom == nil {
		custom = map[string]any{}
	}
	custom["row"] = kind
	if icon != "" {
		custom["icon"] = icon
	}
	f.Meta.Custom = custom
	return f
}

// nestedRow marks a row whose entity (one of modelID's) nests a health model (meta.custom nestedModel, its ID,
// nestedModelName and nestedEntity, "" for its root), for the model's icon and for opening the row.
func (d *Views) nestedRow(ctx context.Context, modelID string, f *data.Frame, e healthmodels.Entity) *data.Frame {
	if icon := d.TypeIcon(ctx, modelID, e); icon != "" {
		f.Meta.Custom.(map[string]any)["typeIcon"] = icon
	}
	if n := d.Opt().NestedModel(modelID, e); n.ID != "" {
		custom := f.Meta.Custom.(map[string]any)
		custom["nestedModel"], custom["nestedModelName"], custom["nestedEntity"] = n.ID, n.Name, d.Opt().NestedTarget(ctx, n)
	}
	return f
}

// nestedSignalIcon is the icon of the signal that carries a nested model's state (a nesting entity's own row).
const nestedSignalIcon = "HealthModel"

// markNested marks the row of a nesting entity's nested-model signal with what it nests (the same meta.custom as
// nestedRow), so the timeline opens it into the nested entity's signals and entities. That is the only way to the nested
// signals of a card the graph folds (the nested entity has no card of its own).
func (d *Views) markNested(ctx context.Context, f *data.Frame, n core.NestedRef) {
	if n.ID == "" {
		return
	}
	custom := f.Meta.Custom.(map[string]any)
	custom["nestedModel"], custom["nestedModelName"], custom["nestedEntity"] = n.ID, n.Name, d.Opt().NestedTarget(ctx, n)
}

// nestedLabel is the name the timeline gives the signal of a nested model: the display name of the nested model's
// root entity (the one the nesting entity references), else the model's name; "" when the entity nests none.
func (d *Views) nestedLabel(ctx context.Context, n core.NestedRef) string {
	if n.ID == "" {
		return ""
	}
	if e, err := d.Sources.Entity(ctx, n.ID, cmp.Or(n.Entity, n.Name)); err == nil {
		return core.DisplayName(*e)
	}
	return n.Name
}

// signalTrends returns one value series per signal, labeled with the signal name, for the sparklines
// in the signals table (Grafana's "Time series to table" transformation turns them into a Trend column).
func (d *Views) signalTrends(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	signals := e.Properties.SignalGroups.AllSignals()
	rows := make([]signalRow, len(signals))
	for i, s := range signals {
		rows[i] = signalRow{name: s.Name, label: cmp.Or(s.DisplayName, s.Name)}
	}
	histories, notice, err := d.signalHistories(ctx, q, dq, rows, states.AggAvg)
	if err != nil {
		return nil, err
	}
	var frames data.Frames
	for i, points := range histories {
		if points != nil {
			frames = append(frames, signalTrendFrame(&signals[i], points))
		}
	}
	if len(frames) > 0 {
		frames[0].Meta = notice
	}
	return frames, nil
}

func (d *Views) entityHistory(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	from, to := dq.TimeRange.From, dq.TimeRange.To
	startState, transitions, endState, err := d.Sources.EntityHistory(ctx, q.ModelID, q.Entity, from, to)
	if err != nil {
		return nil, err
	}
	if now := time.Now(); to.After(now) {
		to = now
	}
	return data.Frames{entityHistoryFrame(q.Entity, from, to, startState, transitions, endState)}, nil
}

// modelTimeline returns each entity's state over the time range as a state frame, in tree order (depth first
// from the root, children by display name, each entity once) and indented by depth, so one state timeline shows
// the model like the portal's Timeline view.
func (d *Views) modelTimeline(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	rels, err := d.Sources.Relationships(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	ordered, _ := treeOrder(entities, rels)
	from, end := dq.TimeRange.From, dq.TimeRange.To
	if now := time.Now(); end.After(now) {
		end = now
	}
	series, failed, err := d.childHistories(ctx, q, ordered, from, end)
	if err != nil {
		return nil, err
	}
	history := map[string][]healthmodels.SignalPoint{}
	for i, s := range series {
		history[ordered[i].Name] = s
	}
	// Like the portal's Timeline: every entity under each of its parents, so a shared one shows more than once.
	// Labels carry the depth as "· " for Grafana's state timeline (it right-aligns them); meta.custom has it for
	// the graph panel's timeline view, which indents.
	var frames data.Frames
	for _, r := range treePaths(entities, rels) {
		s := history[r.entity.Name]
		if s == nil {
			continue
		}
		f := withEntityLabel(stepFrame(strings.Repeat(treeIndent, r.depth)+core.DisplayName(r.entity), s, end), r.entity.Name)
		custom := map[string]any{"row": "entity", "depth": r.depth, "entity": r.entity.Name, "title": core.DisplayName(r.entity)}
		if icon := core.EntityIcon(r.entity); icon != "" {
			custom["icon"] = icon
		}
		if icon := d.TypeIcon(ctx, q.ModelID, r.entity); icon != "" {
			custom["typeIcon"] = icon
		}
		if n := d.Opt().NestedModel(q.ModelID, r.entity); n.ID != "" {
			custom["nestedModel"], custom["nestedModelName"], custom["nestedEntity"] = n.ID, n.Name, d.Opt().NestedTarget(ctx, n)
		}
		f.Meta = &data.FrameMeta{Custom: custom}
		frames = append(frames, f)
	}
	if len(failed) > 0 && len(frames) > 0 {
		frames[0].Meta.Notices = []data.Notice{{Severity: data.NoticeSeverityWarning,
			Text: fmt.Sprintf("History could not be read for: %v", failed)}}
	}
	return frames, nil
}
