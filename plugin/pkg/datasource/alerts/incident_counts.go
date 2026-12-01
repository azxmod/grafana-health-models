package alerts

import (
	"context"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// severities are the columns of incidentCounts, worst first.
var severities = []string{"Sev0", "Sev1", "Sev2", "Sev3", "Sev4"}

// incidentCounts is the incidents of the time range (as the History view lists them) counted per day and severity: a
// time field (the day's start in the query's time zone) and a number per severity, one stacked bar a day. Days
// without an incident count 0.
func (d *Views) incidentCounts(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	alerts, err := d.Opt().Alerts(ctx, q.ModelID, q.Entity, dq.TimeRange.From, dq.TimeRange.To)
	if err != nil && !core.IsNotSupported(err) {
		return nil, err
	}
	rows := d.historyRows(ctx, q.ModelID, alerts, dq.TimeRange.From, dq.TimeRange.To)
	return data.Frames{incidentCountsFrame(rows, dq.TimeRange.From, dq.TimeRange.To, location(q.Timezone))}, nil
}

// location is the IANA zone named, UTC for none or an unknown one.
func location(name string) *time.Location {
	if name != "" && name != "Local" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

func incidentCountsFrame(rows []healthmodels.Alert, from, to time.Time, loc *time.Location) *data.Frame {
	day := func(t time.Time) time.Time {
		y, m, dd := t.In(loc).Date()
		return time.Date(y, m, dd, 0, 0, 0, 0, loc)
	}
	var days []time.Time
	for t := day(from); !t.After(to); t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc) {
		days = append(days, t)
	}
	counts := map[string][]int64{}
	for _, s := range severities {
		counts[s] = make([]int64, len(days))
	}
	for _, a := range rows {
		col, ok := counts[a.Severity]
		if !ok || a.Fired.Before(from) || a.Fired.After(to) {
			continue
		}
		for i := len(days) - 1; i >= 0; i-- {
			if !a.Fired.Before(days[i]) {
				col[i]++
				break
			}
		}
	}
	f := data.NewFrame("incidentCounts", data.NewField("time", nil, days))
	for _, s := range severities {
		f.Fields = append(f.Fields, data.NewField(s, nil, counts[s]))
	}
	return f
}
