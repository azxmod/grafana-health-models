package history

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"golang.org/x/sync/errgroup"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// maxDailyRows is how many entities a dailyStatus query shows; the rest are named in a notice.
const maxDailyRows = 50

// dailyLocation is the zone the days follow: the query's timezone (the dashboard's), UTC when it is empty or unknown.
func dailyLocation(name string) *time.Location {
	if name != "" && name != "Local" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

// dailyEntities are the entities the query shows, in tree order: the chosen ones (q.Entities), else the commitments
// (every entity when OnlyCommitments is false), and how many were left out for the cap.
func dailyEntities(q core.Query, entities []healthmodels.Entity, rels []healthmodels.Relationship) (rows []healthmodels.Entity, over int) {
	ordered, _ := treeOrder(entities, rels)
	chosen := map[string]bool{}
	for _, n := range q.Entities {
		chosen[n] = true
	}
	for _, e := range ordered {
		switch {
		case len(chosen) > 0:
			if !chosen[e.Name] {
				continue
			}
		case q.OnlyCommitments == nil || *q.OnlyCommitments:
			if !healthmodels.IsCommitment(e, healthmodels.ModelName(q.ModelID)) {
				continue
			}
		}
		rows = append(rows, e)
	}
	if len(rows) > maxDailyRows {
		over, rows = len(rows)-maxDailyRows, rows[:maxDailyRows]
	}
	return rows, over
}

// dailyStatus is, per entity, a frame with a row per day (the worst state, the seconds in each state and in
// maintenance), from the state changes the source has (the plugin's
// record, never a signal's history). Days start at midnight in the query's zone.
func (d *Views) dailyStatus(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	rels, err := d.Sources.Relationships(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	rows, over := dailyEntities(q, entities, rels)
	from, to := dq.TimeRange.From, dq.TimeRange.To
	if now := time.Now(); to.After(now) {
		to = now
	}
	loc := dailyLocation(q.Timezone)
	// Maintenance shows on the days for every model; only a custom model's objective leaves it out
	maintenance := d.MaintenanceIntervals(ctx, q.ModelID, from, to)
	excluded := map[string][]states.Interval{}
	if d.Opt().ExcludesMaintenance(q.ModelID) {
		excluded = maintenance
	}
	perEntity := make([][]dayTimes, len(rows))
	var mu sync.Mutex
	var failed []string
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i, e := range rows {
		g.Go(func() error {
			start, transitions, _, err := d.Sources.EntityHistory(gctx, q.ModelID, e.Name, from, to)
			if err != nil {
				if gctx.Err() != nil {
					return err
				}
				mu.Lock()
				failed = append(failed, core.DisplayName(e))
				mu.Unlock()
				return nil
			}
			perEntity[i] = dailyTimes(from, to, loc, start, transitions, excluded[e.Name], maintenance[e.Name])
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	frames := data.Frames{}
	for i, e := range rows {
		if perEntity[i] != nil {
			frames = append(frames, dailyFrame(e, perEntity[i], loc, from, to))
		}
	}
	sort.Strings(failed)
	var notices []data.Notice
	if over > 0 {
		notices = append(notices, data.Notice{Severity: data.NoticeSeverityInfo,
			Text: fmt.Sprintf("Showing %d entities; %d more are left out.", maxDailyRows, over)})
	}
	if len(failed) > 0 {
		notices = append(notices, data.Notice{Severity: data.NoticeSeverityWarning,
			Text: "History could not be read for: " + strings.Join(failed, ", ")})
	}
	if len(notices) > 0 {
		// Without a row to carry them (every history failed), an empty frame does
		if len(frames) == 0 {
			frames = data.Frames{data.NewFrame("Daily status").SetMeta(&data.FrameMeta{})}
		}
		frames[0].Meta.Notices = notices
	}
	return frames, nil
}

var dailyStates = []string{"Healthy", "Degraded", "Unhealthy", "Unknown", "Maintenance"}

// dailyFrame is one entity's days. meta.custom: row "daily", entity, title, state now, the zone's name and the range (ms) the days cover.
func dailyFrame(e healthmodels.Entity, days []dayTimes, loc *time.Location, from, to time.Time) *data.Frame {
	n := len(days)
	day, worst := make([]time.Time, n), make([]string, n)
	secs := map[string][]float64{}
	for _, name := range dailyStates {
		secs[name] = make([]float64, n)
	}
	for i, dt := range days {
		day[i], worst[i] = dt.Start, dt.worst()
		for s, t := range dt.States {
			secs[s][i] = t.Seconds()
		}
		secs["Maintenance"][i] = dt.Maintenance.Seconds()
	}
	f := data.NewFrame(core.DisplayName(e), data.NewField("Day", nil, day), data.NewField("State", data.Labels{"entity": e.Name}, worst))
	for _, name := range dailyStates {
		f.Fields = append(f.Fields, data.NewField(name, nil, secs[name]).SetConfig(&data.FieldConfig{Unit: "s"}))
	}
	now := e.Properties.HealthState
	if now == "" {
		now = "Unknown"
	}
	custom := map[string]any{"row": "daily", "entity": e.Name, "title": core.DisplayName(e), "state": now,
		"timezone": loc.String(), "from": from.UnixMilli(), "to": to.UnixMilli()}
	f.Meta = &data.FrameMeta{Custom: custom}
	return f
}
